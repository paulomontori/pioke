package gui

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	// Scroll bar, on the right edge of the list, with a button at each end.
	scrollX = listRight + 12
	scrollW = 32

	wheelRows = 3 // rows per mouse wheel step
)

// Regions of the scroll bar.
type scrollPart int

const (
	scrollNone scrollPart = iota
	scrollUp
	scrollDown
	scrollTrack
)

func listBottom() int { return selectListStartY + visibleRows*rowHeight }

// scrollPartAt returns the part of the bar at (x, y); the bar only exists if the list does not fit
// on screen.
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

// thumb returns the top and height of the bar's thumb.
func (s *SelectScreen) thumb() (y, h float64) {
	top, track := float64(selectListStartY+scrollW), float64(listBottom()-selectListStartY-2*scrollW)
	h = max(track*float64(visibleRows)/float64(len(s.items)), 24)
	return top + (track-h)*float64(s.scrollOffset)/float64(len(s.items)-visibleRows), h
}

// scrollTo scrolls the list so that the first visible row is offset, without going past the ends,
// and keeps the selection in view.
func (s *SelectScreen) scrollTo(offset int) {
	s.scrollOffset = min(max(offset, 0), max(len(s.items)-visibleRows, 0))
	if len(s.items) > 0 {
		last := min(s.scrollOffset+visibleRows, len(s.items)) - 1
		s.selected = min(max(s.selected, s.scrollOffset), last)
	}
}

// dragTo scrolls the list so that the center of the thumb follows the mouse at y.
func (s *SelectScreen) dragTo(y int) {
	_, h := s.thumb()
	top, track := float64(selectListStartY+scrollW), float64(listBottom()-selectListStartY-2*scrollW)
	at := (float64(y) - top - h/2) / (track - h)
	s.scrollTo(int(at*float64(len(s.items)-visibleRows) + 0.5))
}

// glide moves the selection and stops at the ends, without wrapping around like MoveSelection.
func (s *SelectScreen) glide(delta int) {
	if len(s.items) == 0 {
		return
	}
	s.selected = min(max(s.selected+delta, 0), len(s.items)-1)
	s.ensureSelectedVisible()
}

// heldSteps returns how many songs to move in this frame with a button held for ticks frames: none
// in the first fraction of a second, so that a tap counts as a single song, and then faster and
// faster.
func heldSteps(ticks int) int {
	const delay = 24 // 0.4s
	total := func(ticks int) int {
		t := float64(max(ticks-delay, 0)) / ebiten.DefaultTPS
		return int(6*t + 8*t*t)
	}
	return total(ticks) - total(ticks-1)
}

// updateHeld continues the movement while the keyboard arrow or a button of the bar is held. The
// first step is the tap's (see Navigate and pressScroll); from there on it stops at the end, and
// only a new tap wraps around the list.
func (s *SelectScreen) updateHeld() {
	if s.focused == topNone && !s.enteredList {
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

// pressScroll starts a click on the bar and tells whether (x, y) is on it.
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
	s.focused, s.exportFocused = topNone, false
	return true
}

// wheel scrolls the list with the mouse wheel; the mouse is at (x, y). The song under the mouse
// becomes the selected one.
func (s *SelectScreen) wheel(dy float64, x, y int) {
	if dy == 0 {
		return
	}
	s.wheelRest -= dy * wheelRows // touchpads send fractions
	rows := int(s.wheelRest)
	s.wheelRest -= float64(rows)
	if rows == 0 {
		return
	}
	s.scrollTo(s.scrollOffset + rows)
	if row := s.HitTest(x, y); row >= 0 {
		s.selected = row
	}
	s.focused, s.exportFocused = topNone, false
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
