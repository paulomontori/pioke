package party

import (
	"errors"
	"time"
)

const (
	maxVote = 10
	// presentFor é há quanto tempo, no máximo, um celular com a página aberta deu sinal.
	presentFor = 6 * time.Second
)

var (
	ErrNoVoting = errors.New("Não há ninguém para votar agora.")
	ErrOwnVote  = errors.New("Não vale votar em si mesmo!")
	ErrBadVote  = errors.New("A nota vai de 1 a 10.")
)

// Audience é o que a plateia achou de quem cantou.
type Audience struct {
	Votes   int
	Score   float64 // a média, de 0 a 100 como a nota do PioKe
	Present int     // celulares que podem votar, com a página aberta
}

// voting é a votação de uma música, que vai do começo dela até o resultado sair da tela.
type voting struct {
	song  Playing
	votes map[guest]int
}

type ballot struct {
	Title  string `json:"title"`
	Singer string `json:"singer"`
	Mine   bool   `json:"mine"` // é quem canta, que não vota
	Vote   int    `json:"vote"` // o voto deste celular, ou 0
}

func (s Playing) of(g guest) bool { return s.Singer != "" && s.owner == g }

// vote registra a nota de um celular; votar de novo troca a anterior.
func (p *Party) vote(owner guest, value int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case p.voting == nil:
		return ErrNoVoting
	case p.voting.song.of(owner):
		return ErrOwnVote
	case value < 1 || value > maxVote:
		return ErrBadVote
	}
	p.voting.votes[owner] = value
	return nil
}

// Audience retorna a nota do público até agora.
func (p *Party) Audience() Audience {
	p.mu.Lock()
	defer p.mu.Unlock()
	var a Audience
	if p.voting == nil {
		return a
	}
	for g, t := range p.seen {
		if p.now().Sub(t) > presentFor {
			delete(p.seen, g)
		} else if !p.voting.song.of(g) {
			a.Present++
		}
	}
	for _, v := range p.voting.votes {
		a.Score += float64(v)
		a.Votes++
	}
	if a.Votes > 0 {
		a.Score *= 100 / float64(maxVote*a.Votes)
	}
	return a
}

// CloseVoting encerra a votação.
func (p *Party) CloseVoting() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.voting = nil
}
