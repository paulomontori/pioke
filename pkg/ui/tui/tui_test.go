package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"pioke/pkg/model"
)

func TestSpaceTogglesPause(t *testing.T) {
	calls := 0
	m := NewModel()
	m.Song = &model.Song{Title: "T"}
	m.togglePause = func() { calls++ }

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
	if cmd == nil {
		t.Fatal("espaço deveria pedir a pausa")
	}
	cmd()
	if calls != 1 {
		t.Errorf("pausa chamada %d vezes", calls)
	}

	paused, _ := m.Update(EventMsg(model.PlaybackEvent{State: model.PAUSED}))
	if !strings.Contains(paused.View(), "PAUSADO") {
		t.Error("a tela deveria mostrar a pausa")
	}
	playing, _ := paused.Update(EventMsg(model.PlaybackEvent{State: model.PLAYING}))
	if strings.Contains(playing.View(), "PAUSADO") {
		t.Error("a tela não deveria mostrar a pausa depois de retomar")
	}
}
