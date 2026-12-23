package tui

import (
	"context"
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"pioke/pkg/model"
	"pioke/pkg/song"
	"pioke/pkg/songfile"
	"pioke/pkg/ui"
)

// Model representa o estado do Bubble Tea para a interface do terminal
type Model struct {
	Song       *songfile.Song
	Event      model.PlaybackEvent
	LastLyric  string
	LastChord  string
	PositionMS int64
	Countdown  int

	togglePause func()
}

// NewModel inicializa o modelo padrão do Bubble Tea
func NewModel() Model {
	return Model{}
}

// EventMsg representa a mensagem enviada pelo evento de reprodução
type EventMsg struct {
	model.PlaybackEvent
	Countdown int // ver ui.PlaybackEvent.Countdown
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case EventMsg:
		m.Event = msg.PlaybackEvent
		m.Countdown = msg.Countdown
		if m.Event.ActiveEvent != nil {
			if m.Event.ActiveEvent.Lyric != "" {
				m.LastLyric = m.Event.ActiveEvent.Lyric
			}
			if m.Event.ActiveEvent.ChordStr != "" {
				m.LastChord = m.Event.ActiveEvent.ChordStr
			} else if m.Event.ActiveEvent.Chord != nil {
				m.LastChord = m.Event.ActiveEvent.Chord.Name
			}
		}
		if m.Event.CurrentTimeMS > 0 {
			m.PositionMS = m.Event.CurrentTimeMS
		}
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case " ", "p":
			if toggle := m.togglePause; toggle != nil {
				// Num comando, fora do Update: a pausa espera eventos que passam por este loop.
				return m, func() tea.Msg { toggle(); return nil }
			}
		}
	}
	return m, nil
}

func (m Model) View() string {
	if m.Song == nil {
		return "Aguardando seleção de música...\n"
	}

	seconds := m.PositionMS / 1000
	mins := seconds / 60
	secs := seconds % 60

	res := fmt.Sprintf("=== %s - %s [%02d:%02d] ===\n\n", m.Song.Title, m.Song.Artist, mins, secs)

	if m.LastLyric != "" {
		res += fmt.Sprintf("Letra: %s\n", m.LastLyric)
	} else {
		res += "Letra: ...\n"
	}

	if m.LastChord != "" {
		res += fmt.Sprintf("Acorde: %s\n", m.LastChord)
	}

	if m.Countdown > 0 {
		verb := "Voltando"
		if m.PositionMS == 0 {
			verb = "Começando"
		}
		res += fmt.Sprintf("\n** %s em %d... **\n\n(Espaço: cancelar | q: sair)\n", verb, m.Countdown)
	} else if m.Event.State == model.PAUSED {
		res += "\n** PAUSADO **\n\n(Espaço: continuar | q: sair)\n"
	} else {
		res += "\n(Espaço: pausar | q: sair)\n"
	}
	return res
}

// TerminalUI encapsula o programa Bubble Tea e implementa a interface ui.Renderer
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

// NewTUI cria uma nova instância de TerminalUI
func NewTUI() *TerminalUI {
	return NewTerminalUI()
}

func (t *TerminalUI) SetLibrary(lib *song.Library) {
	t.library = lib
}

func (t *TerminalUI) Init() error {
	if t.library != nil {
		if items, err := t.library.Scan(); err == nil && len(items) > 0 {
			// Carrega a primeira música encontrada por padrão se nenhuma tiver sido definida
			if t.model.Song == nil {
				if s, err := t.library.GetSong(items[0].FilePath); err == nil {
					t.model.Song = s
				}
			}
		}
	}

	t.program = tea.NewProgram(t.model, tea.WithAltScreen())
	return nil
}

func (t *TerminalUI) DisplayHeader(s *songfile.Song) {
	t.model.Song = s
	if t.program != nil {
		t.program.Send(EventMsg{PlaybackEvent: model.PlaybackEvent{
			ActiveEvent: &songfile.TimelineEvent{},
		}})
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
			ActiveEvent:   event.Current,
		},
		Countdown: event.Countdown,
	})
	return nil
}

// OnTogglePause define o que acontece quando a pessoa pede para pausar ou continuar. Chame antes de
// Init.
func (t *TerminalUI) OnTogglePause(toggle func()) {
	t.model.togglePause = toggle
}

func (t *TerminalUI) SetSong(s *songfile.Song) {
	t.model.Song = s
}

func (t *TerminalUI) HandleEvent(event EventMsg) {
	if t.program != nil {
		t.program.Send(event)
	}
}

func (t *TerminalUI) Run() error {
	if t.program == nil {
		return fmt.Errorf("programa TUI não foi inicializado")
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
