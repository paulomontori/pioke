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
	a.backToSelect() // Run chama de novo ao fechar a janela

	select {
	case <-session.Done():
	default:
		t.Error("a reprodução deveria ter sido encerrada")
	}
	if a.state != screenSelect || a.session != nil {
		t.Errorf("estado = %v, esperado tela de seleção", a.state)
	}
}
