package gui

import (
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"pioke/pkg/model"
	"pioke/pkg/ui"
)

type GUIRenderer struct {
	mu          sync.Mutex
	song        *model.Song
	activeEvent *model.TimelineEvent
	positionMS  int64
	paused      bool
	countdown   int
	view        *View

	message      string // aviso passageiro, como o volume
	messageUntil time.Time
}

func NewGUIRenderer() *GUIRenderer {
	return &GUIRenderer{
		view: NewView(),
	}
}

func (g *GUIRenderer) Init() error {
	ebiten.SetWindowSize(1280, 720)
	ebiten.SetWindowTitle("PioKe - Karaoke Player")
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	return nil
}

func (g *GUIRenderer) DisplayHeader(s *model.Song) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.song = s
	g.activeEvent = nil
	g.positionMS = 0
	g.paused = false
	g.countdown = 0
}

func (g *GUIRenderer) RenderTick(event ui.PlaybackEvent) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if event.Song != nil {
		g.song = event.Song
	}
	g.activeEvent = event.Current
	g.positionMS = event.Position
	g.paused = event.Paused
	g.countdown = event.Countdown
	return nil
}

func (g *GUIRenderer) Draw(screen *ebiten.Image) {
	g.mu.Lock()
	song := g.song
	active := g.activeEvent
	pos := g.positionMS
	paused, countdown := g.paused, g.countdown
	message := g.message
	if time.Now().After(g.messageUntil) {
		message = ""
	}
	g.mu.Unlock()

	g.view.Render(screen, song, active, pos, paused, countdown)
	if message != "" {
		g.view.drawCentered(screen, message, g.view.fonts.Preview, ColorCurrent, 110)
	}
}

// ShowMessage mostra um aviso por alguns instantes, sem interromper a música.
func (g *GUIRenderer) ShowMessage(s string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.message, g.messageUntil = s, time.Now().Add(1500*time.Millisecond)
}

func (g *GUIRenderer) Close() error {
	return nil
}

var _ ui.Renderer = (*GUIRenderer)(nil)
