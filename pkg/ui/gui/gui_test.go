package gui

import (
	"testing"

	"pioke/pkg/parser"
	"pioke/pkg/songfile"
	"pioke/pkg/ui"
)

func TestGUIRendererState(t *testing.T) {
	gui := NewGUIRenderer()
	song := parser.FromSong(&songfile.Song{
		Title:  "GUI Test Song",
		Artist: "GUI Test Artist",
	})

	gui.DisplayHeader(song)
	if gui.song == nil || gui.song.Title != "GUI Test Song" {
		t.Errorf("want title 'GUI Test Song', got '%v'", gui.song)
	}

	event := ui.PlaybackEvent{
		Song:     song,
		Position: 500,
		Paused:   true,
	}

	err := gui.RenderTick(event)
	if err != nil {
		t.Fatalf("error in RenderTick: %v", err)
	}

	if gui.positionMS != 500 {
		t.Errorf("want position 500ms, got %d", gui.positionMS)
	}

	if !gui.paused {
		t.Error("expected the paused state")
	}
}
