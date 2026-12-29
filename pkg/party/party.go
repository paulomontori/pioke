// Package party lets the audience take part from their phones: a page on the local network where
// each person searches for songs, puts them in the queue and sends emojis to the screen. It does
// not depend on the graphical interface, which looks up the queue and the reactions here.
package party

import (
	"crypto/sha256"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"pioke/pkg/i18n"
	"pioke/pkg/song"
)

const (
	maxPerPerson = 3 // songs of one person waiting at the same time, so that everyone gets a turn
	maxQueue     = 100
	maxName      = 20

	// Emojis: a burst of reactionBurst and then one every reactionEvery.
	reactionBurst = 6
	reactionEvery = 400 * time.Millisecond
	maxReactions  = 60 // waiting to appear on screen
)

// Emojis are the accepted reactions, by name.
var Emojis = []Emoji{
	{"clap", "👏"}, {"heart", "❤️"}, {"fire", "🔥"}, {"laugh", "😂"}, {"love", "😍"},
	{"party", "🎉"}, {"rock", "🤘"}, {"star", "⭐"}, {"microphone", "🎤"}, {"shock", "😱"},
}

type Emoji struct {
	Name string `json:"name"`
	Char string `json:"char"`
}

var (
	ErrUnknownSong = i18n.Error("I couldn't find that song.")
	ErrNoName      = i18n.Error("Give your name to join the queue.")
	ErrTooMany     = i18n.Error("You already have 3 songs in the queue. Sing one and come back!")
	ErrRepeated    = i18n.Error("That song is already in the queue.")
	ErrFull        = i18n.Error("The queue is full.")
	ErrNotYours    = i18n.Error("That song is no longer in the queue.")
	ErrTooFast     = i18n.Error("Easy! Wait a moment.")
)

// Request is a requested song.
type Request struct {
	ID     int
	Song   song.SongMetadata
	Singer string

	owner guest
}

// Reaction is an emoji sent to the screen.
type Reaction struct {
	Emoji string // the name, see Emojis
	From  string
}

// Playing is the current song.
type Playing struct {
	Title, Artist string
	Singer        string // empty if it was picked on screen
	Status        Status

	owner guest
}

// guest identifies a phone. It is the hash of the code the phone keeps, which is never sent to the
// others.
type guest [sha256.Size]byte

type entry struct {
	song   song.SongMetadata
	search string
	artist int // position in Party.artists
}

// Party is the queue and the reactions of an evening. Several goroutines can use it.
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
	seen      map[guest]time.Time // when each phone last asked for the state
	credit    map[guest]time.Time // when the person gets back the whole burst of emojis
	now       func() time.Time

	decoding sync.Mutex // see serveVideo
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

// cleanName takes out of the name what would disturb the screen.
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

// matches returns the numbers of the songs by artist, or by anyArtist, that have every word of query.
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

// search returns up to limit songs found by matches, starting from number offset, and how many there
// are in all.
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

// cancel takes one of the phone's own requests out of the queue.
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

// Remove takes any request out of the queue: it is for whoever is at the computer.
func (p *Party) Remove(id int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.queue = slices.DeleteFunc(p.queue, func(r Request) bool { return r.ID == id })
}

// Queue returns the requests, in order.
func (p *Party) Queue() []Request {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.queue)
}

// Next takes the first request out of the queue.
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

// SetPlaying tells the phones that r started; an empty r.Singer is a song picked on screen.
func (p *Party) SetPlaying(r Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.commands = nil // the ones left over were for the previous song
	p.playing = &Playing{Status: Status{Speed: 100}, Title: oneLine(r.Song.Title), Artist: oneLine(r.Song.Artist), Singer: r.Singer, owner: r.owner}
	p.voting = &voting{song: *p.playing, votes: map[guest]int{}}
}

// SetIdle tells the phones that no song is playing.
func (p *Party) SetIdle() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.playing, p.commands = nil, nil
}

func (p *Party) react(owner guest, emoji, from string) error {
	if !slices.ContainsFunc(Emojis, func(e Emoji) bool { return e.Name == emoji }) {
		return i18n.Error("Unknown emoji.")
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
	if len(p.credit) > 1000 { // whoever has everything available again does not need to be remembered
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

// TakeReactions returns the reactions that arrived since the last call.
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
	Playing *queued   `json:"playing"`
	Queue   []queued  `json:"queue"`
	Videos  bool      `json:"videos"` // accepts videos
	Voting  *ballot   `json:"voting"` // nil without a vote
	Lang    i18n.Lang `json:"lang"`   // the page follows the language of the computer
}

// state describes the evening to a phone.
func (p *Party) state(owner guest) state {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := state{Queue: []queued{}, Videos: p.videosOn, Lang: i18n.Current()}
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
