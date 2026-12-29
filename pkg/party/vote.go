package party

import (
	"time"

	"pioke/pkg/i18n"
)

const (
	maxVote = 10
	// presentFor is how long ago, at most, a phone with the page open was last heard from.
	presentFor = 6 * time.Second
)

var (
	ErrNoVoting = i18n.Error("There's nobody to vote for right now.")
	ErrOwnVote  = i18n.Error("You can't vote for yourself!")
	ErrBadVote  = i18n.Error("Scores go from 1 to 10.")
)

// Audience is what the audience thought of the singer.
type Audience struct {
	Votes   int
	Score   float64 // the average, from 0 to 100 like PioKe's score
	Present int     // phones that can vote, with the page open
}

// voting is the vote on a song, which goes from its start until the result leaves the screen.
type voting struct {
	song  Playing
	votes map[guest]int
}

type ballot struct {
	Title  string `json:"title"`
	Singer string `json:"singer"`
	Mine   bool   `json:"mine"` // it is the singer, who does not vote
	Vote   int    `json:"vote"` // this phone's vote, or 0
}

func (s Playing) of(g guest) bool { return s.Singer != "" && s.owner == g }

// vote registers a phone's score; voting again replaces the previous one.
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

// Audience returns the audience's score so far.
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

// CloseVoting ends the voting.
func (p *Party) CloseVoting() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.voting = nil
}
