package gui

import (
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"pioke/pkg/i18n"
)

// Search field, between the header and the list.
const (
	searchX      = sidePadding
	searchY      = 98
	searchW      = 560
	searchH      = 34
	searchClearW = 40 // clear button, at the right end of the field
)

func inSearch(x, y int) bool {
	return x >= searchX && x < searchX+searchW && y >= searchY && y < searchY+searchH
}

// clickSearch handles a click on the field and tells whether (x, y) is in it. There is no need to
// click to search: typing always searches.
func (s *SelectScreen) clickSearch(x, y int) bool {
	if !inSearch(x, y) {
		return false
	}
	s.focused, s.exportFocused = topNone, false
	if s.query != "" && x >= searchX+searchW-searchClearW {
		s.SetQuery("")
	}
	return true
}

// typed adds what was typed to the search. Typing with the focus on the buttons goes back to the
// list.
func (s *SelectScreen) typed(chars string, backspace bool) {
	query := strings.TrimLeft(s.query+chars, " ")
	if backspace && query != "" {
		r := []rune(query)
		query = string(r[:len(r)-1])
	}
	if query != s.query {
		s.focused = topNone
		s.SetQuery(query)
	}
}

func (s *SelectScreen) updateSearch() {
	held := inpututil.KeyPressDuration(ebiten.KeyBackspace)
	s.typed(string(ebiten.AppendInputChars(nil)), held == 1 || heldSteps(held) > 0)
}

func (s *SelectScreen) drawSearch(screen *ebiten.Image) {
	vector.FillRect(screen, searchX, searchY, searchW, searchH, ColorOptionBG, false)
	const middle = searchY + searchH/2
	if s.query == "" {
		drawTextAt(screen, i18n.T("Search by song or artist"), s.fonts.Header, ColorUpcoming, searchX+optionPadding, middle, text.AlignStart, text.AlignCenter)
		return
	}
	vector.StrokeRect(screen, searchX, searchY, searchW, searchH, 2, ColorCurrent, false)
	query := tailToWidth(s.query+"_", s.fonts.Header, searchW-searchClearW-2*optionPadding)
	drawTextAt(screen, query, s.fonts.Header, ColorCurrent, searchX+optionPadding, middle, text.AlignStart, text.AlignCenter)
	drawTextAt(screen, "×", s.fonts.Preview, ColorSung, searchX+searchW-searchClearW/2, middle, text.AlignCenter, text.AlignCenter)
}
