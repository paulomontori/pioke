package gui

import (
	"slices"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"pioke/pkg/model"
	"pioke/pkg/ui"
)

type GUIRenderer struct {
	mu         sync.Mutex
	song       *model.Karaoke
	positionMS int64
	paused     bool
	countdown  int
	view       *View

	showNotes bool // mostra as notas e a voz; só faz sentido com microfone
	voice     []voicePoint
	lane      laneStyle

	wheelRest float64 // fração de passo da roda do mouse, para o volume; só o loop do Ebiten usa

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

func (g *GUIRenderer) DisplayHeader(s *model.Karaoke) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.song = s
	g.positionMS = 0
	g.paused = false
	g.countdown = 0
	g.showNotes = false
	g.voice = nil
	g.message = ""
}

func (g *GUIRenderer) RenderTick(event ui.PlaybackEvent) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if event.Song != nil {
		g.song = event.Song
	}
	g.positionMS = event.Position
	g.paused = event.Paused
	g.countdown = event.Countdown
	return nil
}

func (g *GUIRenderer) Draw(screen *ebiten.Image) {
	g.mu.Lock()
	song := g.song
	pos := g.positionMS
	paused, countdown := g.paused, g.countdown
	showNotes, voice := g.showNotes, slices.Clone(g.voice)
	message, style := g.message, g.lane
	if time.Now().After(g.messageUntil) {
		message = ""
	}
	g.mu.Unlock()

	g.view.Render(screen, song, pos, paused, countdown)
	if showNotes && song != nil {
		g.view.lane.draw(screen, pos, voice, style)
	}
	if message != "" {
		g.view.drawCentered(screen, message, g.view.fonts.Preview, ColorCurrent, 110)
	}
}

// SetLane muda como as notas e a voz aparecem.
func (g *GUIRenderer) SetLane(style laneStyle) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.lane = style
}

// now retorna onde a música está. paused também vale na contagem da volta, em que countdown não é 0.
func (g *GUIRenderer) now() (positionMS int64, paused bool, countdown int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.positionMS, g.paused, g.countdown
}

// ShowNotes passa a mostrar as notas da melodia, com a voz por cima (ver AddVoice).
func (g *GUIRenderer) ShowNotes() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.showNotes = true
}

// AddVoice registra a frequência cantada no instante atual da música.
func (g *GUIRenderer) AddVoice(freqHz float64) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.paused {
		return
	}
	for len(g.voice) > 0 && g.voice[0].ms < g.positionMS-notesPastMS {
		g.voice = g.voice[1:]
	}
	g.voice = append(g.voice, voicePoint{g.positionMS, midiOf(freqHz)})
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
