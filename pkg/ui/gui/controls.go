package gui

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// control é um comando disponível durante a música, pelo teclado ou clicando no rodapé.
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
	// Enter também vale: é o "OK" dos controles remotos de TV, que não têm barra de espaço.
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
	controlPadX = 9 // folga de cada lado do texto, que também recebe o clique
)

// controlBox é um comando desenhado no rodapé.
type controlBox struct {
	control control
	label   string
	x, w    float64
}

// controlBoxes posiciona os comandos no rodapé, alinhados à direita.
func controlBoxes(fonts *Fonts, paused bool, countdown int) []controlBox {
	pause := "Espaço pausar"
	switch {
	case countdown > 0:
		pause = "Espaço cancelar"
	case paused:
		pause = "Espaço continuar"
	}
	boxes := []controlBox{
		{control: controlPause, label: pause},
		{control: controlToneDown, label: "←"},
		{control: controlToneUp, label: "→ tom"},
		{control: controlSlower, label: "-"},
		{control: controlFaster, label: "+ velocidade"},
		{control: controlVolumeUp, label: "↑"},
		{control: controlVolumeDown, label: "↓ volume"},
		{control: controlEffect, label: "V voz"},
		{control: controlMenu, label: "M menu"},
		{control: controlSkip, label: "N pular"},
		{control: controlStop, label: "Esc parar"},
	}
	x := float64(screenWidth - sidePadding + controlPadX)
	for i := len(boxes) - 1; i >= 0; i-- {
		boxes[i].w = text.Advance(boxes[i].label, fonts.Small) + 2*controlPadX
		x -= boxes[i].w
		boxes[i].x = x
	}
	return boxes
}

// controlAt retorna o comando do rodapé em (x, y).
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

// pressedControls retorna os comandos pedidos neste quadro, por teclado ou mouse.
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
	g.wheelRest += dy // touchpads mandam frações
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
