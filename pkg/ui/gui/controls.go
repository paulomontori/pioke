package gui

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"pioke/pkg/i18n"
)

// control is a command available during the song, by keyboard or by clicking the footer.
type control int

const (
	controlNone control = iota
	controlPause
	controlToneDown
	controlToneUp
	controlSlower
	controlFaster
	controlVolumeUp
	controlVolumeDown
	controlStop
	controlMenu
	controlEffect
	controlSkip
)

var controlKeys = map[ebiten.Key]control{
	ebiten.KeySpace: controlPause,
	ebiten.KeyP:     controlPause,
	// Enter works too: it is the "OK" of TV remotes, which have no space bar.
	ebiten.KeyEnter:          controlPause,
	ebiten.KeyLeft:           controlToneDown,
	ebiten.KeyRight:          controlToneUp,
	ebiten.KeyMinus:          controlSlower,
	ebiten.KeyNumpadSubtract: controlSlower,
	ebiten.KeyEqual:          controlFaster,
	ebiten.KeyNumpadAdd:      controlFaster,
	ebiten.KeyUp:             controlVolumeUp,
	ebiten.KeyDown:           controlVolumeDown,
	ebiten.KeyEscape:         controlStop,
	ebiten.KeyM:              controlMenu,
	ebiten.KeyF1:             controlMenu,
	ebiten.KeyV:              controlEffect,
	ebiten.KeyN:              controlSkip,
}

const (
	controlsY   = progressBarY + 12
	controlsH   = 32
	controlPadX = 9 // room on each side of the text, which also takes the click
)

// controlBox is a command drawn in the footer.
type controlBox struct {
	control control
	label   string
	x, w    float64
}

// controlBoxes places the commands in the footer, aligned to the right.
func controlBoxes(fonts *Fonts, paused bool, countdown int) []controlBox {
	pause := i18n.T("Space pause")
	switch {
	case countdown > 0:
		pause = i18n.T("Space cancel")
	case paused:
		pause = i18n.T("Space resume")
	}
	boxes := []controlBox{
		{control: controlPause, label: pause},
		{control: controlToneDown, label: "←"},
		{control: controlToneUp, label: i18n.T("→ key")},
		{control: controlSlower, label: "-"},
		{control: controlFaster, label: i18n.T("+ speed")},
		{control: controlVolumeUp, label: "↑"},
		{control: controlVolumeDown, label: i18n.T("↓ volume")},
		{control: controlEffect, label: i18n.T("V voice")},
		{control: controlMenu, label: i18n.T("M menu")},
		{control: controlSkip, label: i18n.T("N skip")},
		{control: controlStop, label: i18n.T("Esc stop")},
	}
	x := float64(screenWidth - sidePadding + controlPadX)
	for i := len(boxes) - 1; i >= 0; i-- {
		boxes[i].w = text.Advance(boxes[i].label, fonts.Small) + 2*controlPadX
		x -= boxes[i].w
		boxes[i].x = x
	}
	return boxes
}

// controlAt returns the footer command at (x, y).
func controlAt(boxes []controlBox, x, y int) control {
	if y < controlsY || y >= controlsY+controlsH {
		return controlNone
	}
	for _, b := range boxes {
		if float64(x) >= b.x && float64(x) < b.x+b.w {
			return b.control
		}
	}
	return controlNone
}

func drawControlBoxes(screen *ebiten.Image, fonts *Fonts, boxes []controlBox, hover control) {
	for _, b := range boxes {
		col := ColorProgressText
		if b.control == hover {
			col = ColorCurrent
		}
		drawTextAt(screen, b.label, fonts.Small, col, b.x+controlPadX, controlsY+controlsH/2, text.AlignStart, text.AlignCenter)
	}
}

// pressedControls returns the commands asked for in this frame, by keyboard or mouse.
func (g *GUIRenderer) pressedControls() []control {
	var out []control
	for _, key := range inpututil.AppendJustPressedKeys(nil) {
		if c, ok := controlKeys[key]; ok {
			out = append(out, c)
		}
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		g.mu.Lock()
		boxes := controlBoxes(g.view.fonts, g.paused, g.countdown)
		g.mu.Unlock()
		x, y := ebiten.CursorPosition()
		if c := controlAt(boxes, x, y); c != controlNone {
			out = append(out, c)
		}
	}
	_, dy := ebiten.Wheel()
	g.wheelRest += dy // touchpads send fractions
	switch {
	case g.wheelRest >= 1:
		g.wheelRest = 0
		out = append(out, controlVolumeUp)
	case g.wheelRest <= -1:
		g.wheelRest = 0
		out = append(out, controlVolumeDown)
	}
	return out
}
