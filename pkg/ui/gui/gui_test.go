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
		t.Errorf("Esperado título 'GUI Test Song', obtido '%v'", gui.song)
	}

	event := ui.PlaybackEvent{
		Song:     song,
		Position: 500,
		Paused:   true,
	}

	err := gui.RenderTick(event)
	if err != nil {
		t.Fatalf("Erro em RenderTick: %v", err)
	}

	if gui.positionMS != 500 {
		t.Errorf("Posição esperada 500ms, obtida %d", gui.positionMS)
	}

	if !gui.paused {
		t.Error("esperava o estado de pausa")
	}
}
