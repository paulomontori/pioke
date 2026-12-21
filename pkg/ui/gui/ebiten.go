package gui

import (
	"sync"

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
	view        *View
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
	return nil
}

func (g *GUIRenderer) Draw(screen *ebiten.Image) {
	g.mu.Lock()
	song := g.song
	active := g.activeEvent
	pos := g.positionMS
	paused := g.paused
	g.mu.Unlock()

	g.view.Render(screen, song, active, pos, paused)
}

func (g *GUIRenderer) Close() error {
	return nil
}

var _ ui.Renderer = (*GUIRenderer)(nil)
