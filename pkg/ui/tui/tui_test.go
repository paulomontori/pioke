package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"pioke/pkg/model"
	"pioke/pkg/songfile"
)

func TestSpaceTogglesPause(t *testing.T) {
	calls := 0
	m := NewModel()
	m.Song = &songfile.Song{Title: "T"}
	m.togglePause = func() { calls++ }

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
	if cmd == nil {
		t.Fatal("espaço deveria pedir a pausa")
	}
	cmd()
	if calls != 1 {
		t.Errorf("pausa chamada %d vezes", calls)
	}

	starting, _ := m.Update(EventMsg{PlaybackEvent: model.PlaybackEvent{State: model.PAUSED}, Countdown: 3})
	if !strings.Contains(starting.View(), "Começando em 3") {
		t.Error("antes de a música começar, a contagem não é uma volta")
	}

	paused, _ := m.Update(EventMsg{PlaybackEvent: model.PlaybackEvent{State: model.PAUSED}})
	if !strings.Contains(paused.View(), "PAUSADO") {
		t.Error("a tela deveria mostrar a pausa")
	}
	counting, _ := paused.Update(EventMsg{PlaybackEvent: model.PlaybackEvent{State: model.PAUSED, CurrentTimeMS: 5000}, Countdown: 2})
	if !strings.Contains(counting.View(), "Voltando em 2") {
		t.Error("a tela deveria mostrar a contagem")
	}
	playing, _ := counting.Update(EventMsg{PlaybackEvent: model.PlaybackEvent{State: model.PLAYING}})
	if strings.Contains(playing.View(), "PAUSADO") || strings.Contains(playing.View(), "Voltando") {
		t.Error("a tela não deveria mostrar a pausa depois de retomar")
	}
}
