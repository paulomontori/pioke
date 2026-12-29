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
		t.Fatal("space should ask for the pause")
	}
	cmd()
	if calls != 1 {
		t.Errorf("pause called %d times", calls)
	}

	starting, _ := m.Update(EventMsg{PlaybackEvent: model.PlaybackEvent{State: model.PAUSED}, Countdown: 3})
	if !strings.Contains(starting.View(), "Starting in 3") {
		t.Error("before the song starts, the countdown is not a resume")
	}

	paused, _ := m.Update(EventMsg{PlaybackEvent: model.PlaybackEvent{State: model.PAUSED}})
	if !strings.Contains(paused.View(), "PAUSED") {
		t.Error("the screen should show the pause")
	}
	counting, _ := paused.Update(EventMsg{PlaybackEvent: model.PlaybackEvent{State: model.PAUSED, CurrentTimeMS: 5000}, Countdown: 2})
	if !strings.Contains(counting.View(), "Resuming in 2") {
		t.Error("the screen should show the countdown")
	}
	playing, _ := counting.Update(EventMsg{PlaybackEvent: model.PlaybackEvent{State: model.PLAYING}})
	if strings.Contains(playing.View(), "PAUSED") || strings.Contains(playing.View(), "Resuming") {
		t.Error("the screen should not show the pause after resuming")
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
	if v := at(m, 1500); !strings.Contains(v, "Lyrics: um dois\n") || !strings.Contains(v, "Chord: G7\n") {
		t.Errorf("first line:\n%s", v)
	}
	if v := at(m, 2500); !strings.Contains(v, "Lyrics: três quatro\n") {
		t.Errorf("second line:\n%s", v)
	}
	narrow, _ := m.Update(tea.WindowSizeMsg{Width: 13, Height: 20})
	if v := at(narrow, 2500); !strings.Contains(v, "Lyrics: três\n") {
		t.Errorf("narrow terminal:\n%s", v)
	}
}
