package tui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-runewidth"

	"pioke/pkg/i18n"
	"pioke/pkg/model"
	"pioke/pkg/song"
	"pioke/pkg/ui"
	"pioke/pkg/ui/lyrics"
)

// Model is the Bubble Tea state of the terminal interface
type Model struct {
	Song       *model.Karaoke
	Event      model.PlaybackEvent
	PositionMS int64
	Countdown  int

	width        int           // of the terminal, in columns; 0 = not known yet
	spans        []lyrics.Span // of Song, see layout
	lines        [][]lyrics.Span
	laidOut      *model.Karaoke // song and width that lines corresponds to
	laidOutWidth int

	togglePause func()
}

// NewModel creates the default Bubble Tea model
func NewModel() Model {
	return Model{}
}

// EventMsg is the message sent by the playback event
type EventMsg struct {
	model.PlaybackEvent
	Countdown int // see ui.PlaybackEvent.Countdown
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case EventMsg:
		m.Event = msg.PlaybackEvent
		m.Countdown = msg.Countdown
		if m.Event.CurrentTimeMS > 0 {
			m.PositionMS = m.Event.CurrentTimeMS
		}
	case tea.WindowSizeMsg:
		m.width = msg.Width
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case " ", "p":
			if toggle := m.togglePause; toggle != nil {
				// In a command, outside Update: the pause waits for events that go through this
				// loop.
				return m, func() tea.Msg { toggle(); return nil }
			}
		}
	}
	return m.layout(), nil
}

// lyricPrefix comes before the lyrics, and takes up part of the line.
func lyricPrefix() string { return i18n.T("Lyrics: ") }

// layout breaks the lyrics into lines when the song or the terminal width changes.
func (m Model) layout() Model {
	width := m.width
	if width <= 0 {
		width = 80
	}
	if m.Song != m.laidOut || width != m.laidOutWidth {
		m.laidOut, m.laidOutWidth = m.Song, width
		m.spans = lyrics.Spans(m.Song)
		m.lines = lyrics.Wrap(m.spans, float64(width-len(lyricPrefix())), func(s string) float64 {
			return float64(runewidth.StringWidth(strings.TrimRight(s, " ")))
		})
	}
	return m
}

func (m Model) View() string {
	if m.Song == nil {
		return i18n.T("Waiting for a song...\n")
	}

	seconds := m.PositionMS / 1000
	mins := seconds / 60
	secs := seconds % 60

	title := m.Song.Title
	if m.Song.Artist != "" {
		title += " - " + m.Song.Artist
	}
	res := fmt.Sprintf("=== %s [%02d:%02d] ===\n\n", title, mins, secs)

	line := "..."
	if len(m.lines) > 0 {
		line = strings.TrimSpace(lyrics.Text(m.lines[lyrics.LineOf(m.lines, lyrics.Active(m.spans, m.PositionMS))]))
	}
	res += lyricPrefix() + line + "\n"

	if chord := m.Song.ChordAt(m.PositionMS); chord != "" {
		res += i18n.Sprintf("Chord: %s\n", chord)
	}

	if m.Countdown > 0 {
		notice := i18n.T("Resuming in %d...")
		if m.PositionMS == 0 {
			notice = i18n.T("Starting in %d...")
		}
		res += "\n** " + fmt.Sprintf(notice, m.Countdown) + " **\n" + i18n.T("\n(Space: cancel | q: quit)\n")
	} else if m.Event.State == model.PAUSED {
		res += i18n.T("\n** PAUSED **\n\n(Space: resume | q: quit)\n")
	} else {
		res += i18n.T("\n(Space: pause | q: quit)\n")
	}
	return res
}

// TerminalUI wraps the Bubble Tea program and implements the ui.Renderer interface
type TerminalUI struct {
	program *tea.Program
	model   Model
	ctx     context.Context
	library *song.Library
}

func NewTerminalUI() *TerminalUI {
	return &TerminalUI{
		model: NewModel(),
	}
}

// NewTUI creates a new TerminalUI
func NewTUI() *TerminalUI {
	return NewTerminalUI()
}

func (t *TerminalUI) SetLibrary(lib *song.Library) {
	t.library = lib
}

func (t *TerminalUI) Init() error {
	if t.library != nil && t.model.Song == nil {
		// Without a song set, load the first one found
		if items, err := t.library.Scan(); err == nil && len(items) > 0 {
			if s, err := t.library.GetSong(items[0].FilePath); err == nil {
				t.model.Song = s
			}
		}
	}

	t.program = tea.NewProgram(t.model.layout(), tea.WithAltScreen())
	return nil
}

func (t *TerminalUI) DisplayHeader(s *model.Karaoke) {
	t.model.Song = s
	if t.program != nil {
		t.program.Send(EventMsg{})
	}
}

func (t *TerminalUI) RenderTick(event ui.PlaybackEvent) error {
	if event.Song != nil {
		t.model.Song = event.Song
	}
	state := model.PLAYING
	if event.Paused {
		state = model.PAUSED
	}
	t.HandleEvent(EventMsg{
		PlaybackEvent: model.PlaybackEvent{
			State:         state,
			CurrentTimeMS: event.Position,
		},
		Countdown: event.Countdown,
	})
	return nil
}

// OnTogglePause sets what happens when the person asks to pause or resume. Call it before Init.
func (t *TerminalUI) OnTogglePause(toggle func()) {
	t.model.togglePause = toggle
}

func (t *TerminalUI) SetSong(s *model.Karaoke) {
	t.model.Song = s
}

func (t *TerminalUI) HandleEvent(event EventMsg) {
	if t.program != nil {
		t.program.Send(event)
	}
}

func (t *TerminalUI) Run() error {
	if t.program == nil {
		return i18n.Errorf("the TUI program was not started")
	}

	_, err := t.program.Run()
	return err
}

func (t *TerminalUI) Close() error {
	if t.program != nil {
		t.program.Quit()
	}
	return nil
}

var _ ui.Renderer = (*TerminalUI)(nil)
