package gui

import (
	"pioke/pkg/synth"
	"testing"

	"pioke/pkg/parser"
	"pioke/pkg/playback"
	"pioke/pkg/songfile"
)

func TestBackToSelectStopsPlayback(t *testing.T) {
	s := parser.FromSong(&songfile.Song{Title: "T", Timeline: []songfile.TimelineEvent{{DurationMS: 20000}}})
	session := playback.Start(s, NewGUIRenderer(), synth.NewStream(nil), playback.Options{})
	a := &App{state: screenPlayback, session: session}

	a.backToSelect()
	a.backToSelect() // Run calls it again when the window closes

	select {
	case <-session.Done():
	default:
		t.Error("the playback should have been stopped")
	}
	if a.state != screenSelect || a.session != nil {
		t.Errorf("state = %v, want the selection screen", a.state)
	}
}
