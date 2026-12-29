package party

import (
	"slices"

	"pioke/pkg/i18n"
)

// Command is a request from the person singing, from their phone, about their own song.
type Command string

const (
	Start    Command = "start" // start now, for whoever is next in the queue
	Pause    Command = "pause"
	Resume   Command = "resume"
	ToneUp   Command = "tone-up"
	ToneDown Command = "tone-down"
	Faster   Command = "faster"
	Slower   Command = "slower"
	Skip     Command = "skip" // give up the song and go to the next one in the queue
)

var songCommands = []Command{Pause, Resume, ToneUp, ToneDown, Faster, Slower, Skip}

const maxCommands = 8 // waiting for the screen to handle them

var (
	ErrNotSinging = i18n.Error("Only the person singing can change the song.")
	ErrNotNext    = i18n.Error("It's not your turn yet.")
	ErrBadCommand = i18n.Error("Unknown command.")
)

// Status is how the current song is playing.
type Status struct {
	Paused bool `json:"paused"`
	Tone   int  `json:"tone"`  // in semitones
	Speed  int  `json:"speed"` // as a percentage of the original
}

// SetStatus tells the phones how the song is playing.
func (p *Party) SetStatus(s Status) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.playing != nil {
		p.playing.Status = s
	}
}

// control keeps a command, if owner may give it.
func (p *Party) control(owner guest, c Command) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case c == Start:
		if p.playing != nil || len(p.queue) == 0 || p.queue[0].owner != owner {
			return ErrNotNext
		}
	case !slices.Contains(songCommands, c):
		return ErrBadCommand
	case p.playing == nil || !p.playing.of(owner):
		return ErrNotSinging
	}
	if len(p.commands) >= maxCommands {
		return ErrTooFast
	}
	p.commands = append(p.commands, c)
	return nil
}

// TakeCommands returns the commands that arrived since the last call.
func (p *Party) TakeCommands() []Command {
	p.mu.Lock()
	defer p.mu.Unlock()
	c := p.commands
	p.commands = nil
	return c
}
