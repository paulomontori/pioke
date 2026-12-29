// Package party deixa a plateia participar pelo celular: uma página na rede local em que cada um busca
// músicas, põe na fila e manda emojis para a tela. Não depende da interface gráfica, que consulta a fila e
// as reações aqui.
package party

import (
	"crypto/sha256"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"pioke/pkg/song"
)

const (
	maxPerPerson = 3 // músicas de uma pessoa esperando ao mesmo tempo, para sobrar vez para todos
	maxQueue     = 100
	maxName      = 20

	// Emojis: uma rajada de reactionBurst e depois um a cada reactionEvery.
	reactionBurst = 6
	reactionEvery = 400 * time.Millisecond
	maxReactions  = 60 // esperando para aparecer na tela
)

// Emojis são as reações aceitas, pelo nome.
var Emojis = []Emoji{
	{"palmas", "👏"}, {"coracao", "❤️"}, {"fogo", "🔥"}, {"risada", "😂"}, {"apaixonado", "😍"},
	{"festa", "🎉"}, {"rock", "🤘"}, {"estrela", "⭐"}, {"microfone", "🎤"}, {"susto", "😱"},
}

type Emoji struct {
	Name string `json:"name"`
	Char string `json:"char"`
}

var (
	ErrUnknownSong = errors.New("Não achei essa música.")
	ErrNoName      = errors.New("Diga seu nome para entrar na fila.")
	ErrTooMany     = errors.New("Você já tem 3 músicas na fila. Cante uma e volte!")
	ErrRepeated    = errors.New("Essa música já está na fila.")
	ErrFull        = errors.New("A fila está cheia.")
	ErrNotYours    = errors.New("Essa música não está mais na fila.")
	ErrTooFast     = errors.New("Calma! Espere um pouquinho.")
)

// Request é uma música pedida.
type Request struct {
	ID     int
	Song   song.SongMetadata
	Singer string

	owner guest
}

// Reaction é um emoji mandado para a tela.
type Reaction struct {
	Emoji string // o nome, ver Emojis
	From  string
}

// Playing é a música do momento.
type Playing struct {
	Title, Artist string
	Singer        string // vazio se foi escolhida na tela
	Status        Status

	owner guest
}

// guest identifica um celular. É o resumo do código que ele guarda, que nunca volta para os outros.
type guest [sha256.Size]byte

type entry struct {
	song   song.SongMetadata
	search string
	artist int // posição em Party.artists
}

// Party é a fila e as reações de uma noite. Pode ser usada por várias goroutines.
type Party struct {
	catalog []entry
	artists []artist

	mu        sync.Mutex
	queue     []Request
	lastID    int
	playing   *Playing
	reactions []Reaction
	commands  []Command
	videos    []Video
	videosOn  bool
	lastVideo map[guest]time.Time
	voting    *voting
	seen      map[guest]time.Time // quando cada celular perguntou o estado pela última vez
	credit    map[guest]time.Time // quando a pessoa volta a ter todos os emojis da rajada
	now       func() time.Time

	decoding sync.Mutex // ver serveVideo
}

func New(songs []song.SongMetadata) *Party {
	p := &Party{credit: map[guest]time.Time{}, lastVideo: map[guest]time.Time{}, seen: map[guest]time.Time{}, videosOn: true, now: time.Now}
	for _, s := range songs {
		s.Title, s.Artist = oneLine(s.Title), oneLine(s.Artist)
		p.catalog = append(p.catalog, entry{song: s, search: song.Normalize(s.Title + " " + s.Artist)})
	}
	p.artists = groupArtists(p.catalog)
	return p
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// cleanName tira do nome o que atrapalharia a tela.
func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	r := []rune(oneLine(s))
	return strings.TrimSpace(string(r[:min(len(r), maxName)]))
}

type found struct {
	id   int
	song song.SongMetadata
}

const anyArtist = -1

// matches retorna os números das músicas do artista, ou de anyArtist, que têm todas as palavras de query.
func (p *Party) matches(query string, artist int) []int {
	words := strings.Fields(song.Normalize(query))
	var out []int
	for i, e := range p.catalog {
		if artist != anyArtist && e.artist != artist {
			continue
		}
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(e.search, w) }) {
			out = append(out, i)
		}
	}
	return out
}

// search retorna até limit músicas encontradas por matches, a partir da de número offset, e quantas são ao
// todo.
func (p *Party) search(query string, artist, offset, limit int) (page []found, total int) {
	all := p.matches(query, artist)
	for _, i := range all[min(offset, len(all)):min(offset+limit, len(all))] {
		page = append(page, found{i, p.catalog[i].song})
	}
	return page, len(all)
}

func (p *Party) add(owner guest, songID int, singer string) error {
	singer = cleanName(singer)
	if songID < 0 || songID >= len(p.catalog) {
		return ErrUnknownSong
	}
	if singer == "" {
		return ErrNoName
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	picked := p.catalog[songID].song
	mine := 0
	for _, r := range p.queue {
		if r.Song.FilePath == picked.FilePath {
			return ErrRepeated
		}
		if r.owner == owner {
			mine++
		}
	}
	switch {
	case mine >= maxPerPerson:
		return ErrTooMany
	case len(p.queue) >= maxQueue:
		return ErrFull
	}
	p.lastID++
	p.queue = append(p.queue, Request{ID: p.lastID, Song: picked, Singer: singer, owner: owner})
	return nil
}

// cancel tira da fila um pedido do próprio celular.
func (p *Party) cancel(owner guest, id int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	i := slices.IndexFunc(p.queue, func(r Request) bool { return r.ID == id && r.owner == owner })
	if i < 0 {
		return ErrNotYours
	}
	p.queue = slices.Delete(p.queue, i, i+1)
	return nil
}

// Remove tira da fila qualquer pedido: é para quem está no computador.
func (p *Party) Remove(id int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.queue = slices.DeleteFunc(p.queue, func(r Request) bool { return r.ID == id })
}

// Queue retorna os pedidos, na ordem.
func (p *Party) Queue() []Request {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.queue)
}

// Next tira da fila o primeiro pedido.
func (p *Party) Next() (Request, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.queue) == 0 {
		return Request{}, false
	}
	r := p.queue[0]
	p.queue = slices.Delete(p.queue, 0, 1)
	return r, true
}

// SetPlaying conta aos celulares que r começou; r.Singer vazio é uma música escolhida na tela.
func (p *Party) SetPlaying(r Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.commands = nil // os que sobraram eram para a música anterior
	p.playing = &Playing{Status: Status{Speed: 100}, Title: oneLine(r.Song.Title), Artist: oneLine(r.Song.Artist), Singer: r.Singer, owner: r.owner}
	p.voting = &voting{song: *p.playing, votes: map[guest]int{}}
}

// SetIdle conta aos celulares que não há música tocando.
func (p *Party) SetIdle() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.playing, p.commands = nil, nil
}

func (p *Party) react(owner guest, emoji, from string) error {
	if !slices.ContainsFunc(Emojis, func(e Emoji) bool { return e.Name == emoji }) {
		return errors.New("Emoji desconhecido.")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	full := p.credit[owner]
	if full.Before(now) {
		full = now
	}
	if full.Sub(now) > (reactionBurst-1)*reactionEvery {
		return ErrTooFast
	}
	if len(p.credit) > 1000 { // quem já está com tudo liberado não precisa ser lembrado
		for g, t := range p.credit {
			if t.Before(now) {
				delete(p.credit, g)
			}
		}
	}
	p.credit[owner] = full.Add(reactionEvery)
	if len(p.reactions) < maxReactions {
		p.reactions = append(p.reactions, Reaction{emoji, cleanName(from)})
	}
	return nil
}

// TakeReactions retorna as reações que chegaram desde a última chamada.
func (p *Party) TakeReactions() []Reaction {
	p.mu.Lock()
	defer p.mu.Unlock()
	r := p.reactions
	p.reactions = nil
	return r
}

type queued struct {
	ID     int    `json:"id"`
	Title  string `json:"title"`
	Artist string `json:"artist"`
	Singer string `json:"singer"`
	Mine   bool   `json:"mine"`

	*Status
}

type state struct {
	Playing *queued  `json:"playing"`
	Queue   []queued `json:"queue"`
	Videos  bool     `json:"videos"` // aceita vídeos
	Voting  *ballot  `json:"voting"` // nil sem votação
}

// state descreve a noite para um celular.
func (p *Party) state(owner guest) state {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := state{Queue: []queued{}, Videos: p.videosOn}
	if p.now().Sub(p.seen[owner]) > time.Second && (len(p.seen) < 1000 || !p.seen[owner].IsZero()) {
		p.seen[owner] = p.now()
	}
	if v := p.voting; v != nil {
		s.Voting = &ballot{Title: v.song.Title, Singer: v.song.Singer, Mine: v.song.of(owner), Vote: v.votes[owner]}
	}
	if n := p.playing; n != nil {
		status := n.Status
		s.Playing = &queued{Title: n.Title, Artist: n.Artist, Singer: n.Singer, Mine: n.of(owner), Status: &status}
	}
	for _, r := range p.queue {
		s.Queue = append(s.Queue, queued{ID: r.ID, Title: r.Song.Title, Artist: r.Song.Artist, Singer: r.Singer, Mine: r.owner == owner})
	}
	return s
}
