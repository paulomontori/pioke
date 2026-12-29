package ui

import (
	"pioke/pkg/model"
)

// PlaybackEvent is the state sent to the UI on every tick or event
type PlaybackEvent struct {
	Song     *model.Karaoke
	Position int64 // Elapsed time in milliseconds
	Paused   bool
	// Countdown is how many seconds are left for the song to resume from a pause (3, 2, 1), or 0
	// outside the countdown. During it, Paused is still true.
	Countdown int
}

// Renderer is the generic interface for UI displays (TUI, GUI, Web)
type Renderer interface {
	Init() error
	DisplayHeader(s *model.Karaoke)
	RenderTick(event PlaybackEvent) error
	Close() error
}
