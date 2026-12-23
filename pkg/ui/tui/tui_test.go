package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"pioke/pkg/model"
	"pioke/pkg/parser"
	"pioke/pkg/songfile"
)

func TestSpaceTogglesPause(t *testing.T) {
	calls := 0
	m := NewModel()
	m.Song = parser.FromSong(&songfile.Song{Title: "T"})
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

func TestShowsOneLineAtATime(t *testing.T) {
	m := NewModel()
	m.Song = &model.Karaoke{Title: "T", DurationMS: 4000,
		Chords: []model.Chord{{DurationMS: 1000, Name: "C"}, {StartMS: 1000, DurationMS: 3000, Name: "G7"}},
		Lyrics: []model.Syllable{
			{DurationMS: 1000, Text: "um "}, {StartMS: 1000, DurationMS: 1000, Text: "dois "},
			{StartMS: 2000, DurationMS: 1000, Text: "três ", Break: model.LineBreak}, {StartMS: 3000, DurationMS: 1000, Text: "quatro"},
		}}
	at := func(m tea.Model, ms int64) string {
		m, _ = m.Update(EventMsg{PlaybackEvent: model.PlaybackEvent{State: model.PLAYING, CurrentTimeMS: ms}})
		return m.View()
	}
	if v := at(m, 1500); !strings.Contains(v, "Letra: um dois\n") || !strings.Contains(v, "Acorde: G7\n") {
		t.Errorf("primeira linha:\n%s", v)
	}
	if v := at(m, 2500); !strings.Contains(v, "Letra: três quatro\n") {
		t.Errorf("segunda linha:\n%s", v)
	}
	narrow, _ := m.Update(tea.WindowSizeMsg{Width: 13, Height: 20})
	if v := at(narrow, 2500); !strings.Contains(v, "Letra: três\n") {
		t.Errorf("terminal estreito:\n%s", v)
	}
}
