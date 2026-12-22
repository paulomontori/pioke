package gui

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	// Barra de rolagem, na margem direita da lista, com um botão em cada ponta.
	scrollX = screenWidth - sidePadding + 12
	scrollW = 32

	wheelRows = 3 // linhas por passo da roda do mouse
)

// Regiões da barra de rolagem.
type scrollPart int

const (
	scrollNone scrollPart = iota
	scrollUp
	scrollDown
	scrollTrack
)

func listBottom() int { return selectListStartY + visibleRows*rowHeight }

// scrollPartAt retorna a parte da barra em (x, y); a barra só existe se a lista não cabe na tela.
func (s *SelectScreen) scrollPartAt(x, y int) scrollPart {
	if len(s.items) <= visibleRows || x < scrollX || x >= scrollX+scrollW || y < selectListStartY || y >= listBottom() {
		return scrollNone
	}
	switch {
	case y < selectListStartY+scrollW:
		return scrollUp
	case y >= listBottom()-scrollW:
		return scrollDown
	default:
		return scrollTrack
	}
}

// thumb retorna o topo e a altura do marcador da barra.
func (s *SelectScreen) thumb() (y, h float64) {
	top, track := float64(selectListStartY+scrollW), float64(listBottom()-selectListStartY-2*scrollW)
	h = max(track*float64(visibleRows)/float64(len(s.items)), 24)
	return top + (track-h)*float64(s.scrollOffset)/float64(len(s.items)-visibleRows), h
}

// scrollTo rola a lista para a primeira linha visível ser offset, sem passar das pontas, e mantém a seleção
// à vista.
func (s *SelectScreen) scrollTo(offset int) {
	s.scrollOffset = min(max(offset, 0), max(len(s.items)-visibleRows, 0))
	if len(s.items) > 0 {
		last := min(s.scrollOffset+visibleRows, len(s.items)) - 1
		s.selected = min(max(s.selected, s.scrollOffset), last)
	}
}

// dragTo rola a lista para o centro do marcador acompanhar o mouse em y.
func (s *SelectScreen) dragTo(y int) {
	_, h := s.thumb()
	top, track := float64(selectListStartY+scrollW), float64(listBottom()-selectListStartY-2*scrollW)
	at := (float64(y) - top - h/2) / (track - h)
	s.scrollTo(int(at*float64(len(s.items)-visibleRows) + 0.5))
}

// glide desloca a seleção parando nas pontas, sem dar a volta como MoveSelection.
func (s *SelectScreen) glide(delta int) {
	if len(s.items) == 0 {
		return
	}
	s.selected = min(max(s.selected+delta, 0), len(s.items)-1)
	s.ensureSelectedVisible()
}

// heldSteps retorna quantas músicas andar neste quadro com um botão segurado há ticks quadros: nada na
// primeira fração de segundo, para um toque valer uma música só, e depois cada vez mais rápido.
func heldSteps(ticks int) int {
	const delay = 24 // 0,4s
	total := func(ticks int) int {
		t := float64(max(ticks-delay, 0)) / ebiten.DefaultTPS
		return int(6*t + 8*t*t)
	}
	return total(ticks) - total(ticks-1)
}

// updateHeld continua o movimento enquanto a seta do teclado ou um botão da barra está segurado. O primeiro
// passo é o do toque (ver Navigate e pressScroll); dali em diante para na ponta, e só um toque novo dá a
// volta na lista.
func (s *SelectScreen) updateHeld() {
	if s.focusedOption < 0 && !s.enteredList {
		s.glide(heldSteps(inpututil.KeyPressDuration(ebiten.KeyDown)))
		s.glide(-heldSteps(inpututil.KeyPressDuration(ebiten.KeyUp)))
	}
	if !ebiten.IsKeyPressed(ebiten.KeyDown) {
		s.enteredList = false
	}

	held := inpututil.MouseButtonPressDuration(ebiten.MouseButtonLeft)
	if held == 0 {
		s.pressed = scrollNone
	}
	switch s.pressed {
	case scrollDown:
		s.glide(heldSteps(held))
	case scrollUp:
		s.glide(-heldSteps(held))
	case scrollTrack:
		_, y := ebiten.CursorPosition()
		s.dragTo(y)
	}
}

// pressScroll começa um clique na barra e informa se (x, y) está nela.
func (s *SelectScreen) pressScroll(x, y int) bool {
	s.pressed = s.scrollPartAt(x, y)
	switch s.pressed {
	case scrollNone:
		return false
	case scrollDown:
		s.MoveSelection(1)
	case scrollUp:
		s.MoveSelection(-1)
	case scrollTrack:
		s.dragTo(y)
	}
	s.focusedOption, s.exportFocused = -1, false
	return true
}

// wheel rola a lista com a roda do mouse, que está em (x, y). A música sob o mouse passa a ser a selecionada.
func (s *SelectScreen) wheel(dy float64, x, y int) {
	if dy == 0 {
		return
	}
	s.wheelRest -= dy * wheelRows // touchpads mandam frações
	rows := int(s.wheelRest)
	s.wheelRest -= float64(rows)
	if rows == 0 {
		return
	}
	s.scrollTo(s.scrollOffset + rows)
	if row := s.HitTest(x, y); row >= 0 {
		s.selected = row
	}
	s.focusedOption, s.exportFocused = -1, false
}

func (s *SelectScreen) drawScrollbar(screen *ebiten.Image) {
	if len(s.items) <= visibleRows {
		return
	}
	button := func(y int, label string, part scrollPart) {
		vector.FillRect(screen, scrollX, float32(y), scrollW, scrollW, ColorOptionBG, false)
		col := ColorHeader
		if s.pressed == part {
			col = ColorCurrent
		}
		drawTextAt(screen, label, s.fonts.Header, col, scrollX+scrollW/2, float64(y)+scrollW/2, text.AlignCenter, text.AlignCenter)
	}
	button(selectListStartY, "↑", scrollUp)
	button(listBottom()-scrollW, "↓", scrollDown)

	const inset = 10
	vector.FillRect(screen, scrollX+inset, selectListStartY+scrollW, scrollW-2*inset, float32(listBottom()-selectListStartY-2*scrollW), ColorOptionBG, false)
	y, h := s.thumb()
	col := ColorUpcoming
	if s.pressed == scrollTrack {
		col = ColorCurrent
	}
	vector.FillRect(screen, scrollX+inset, float32(y), scrollW-2*inset, float32(h), col, false)
}
