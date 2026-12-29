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

	showNotes bool // shows the notes and the voice; only makes sense with a microphone
	voice     []voicePoint
	lane      laneStyle

	wheelRest float64 // fraction of a mouse wheel step, for the volume; only the Ebiten loop uses it

	message      string // passing notice, such as the volume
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

// SetLane changes how the notes and the voice appear.
func (g *GUIRenderer) SetLane(style laneStyle) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.lane = style
}

// now returns where the song is. paused is also true during the countdown to resume, when countdown
// is not 0.
func (g *GUIRenderer) now() (positionMS int64, paused bool, countdown int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.positionMS, g.paused, g.countdown
}

// ShowNotes starts showing the notes of the melody, with the voice over them (see AddVoice).
func (g *GUIRenderer) ShowNotes() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.showNotes = true
}

// AddVoice registers the frequency sung at the current moment of the song.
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

// ShowMessage shows a notice for a few moments, without interrupting the song.
func (g *GUIRenderer) ShowMessage(s string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.message, g.messageUntil = s, time.Now().Add(1500*time.Millisecond)
}

func (g *GUIRenderer) Close() error {
	return nil
}

var _ ui.Renderer = (*GUIRenderer)(nil)
