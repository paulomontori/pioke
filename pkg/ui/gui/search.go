package gui

import (
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Campo de busca, entre o cabeçalho e a lista.
const (
	searchX      = sidePadding
	searchY      = 98
	searchW      = 560
	searchH      = 34
	searchClearW = 40 // botão de limpar, na ponta direita do campo
)

func inSearch(x, y int) bool {
	return x >= searchX && x < searchX+searchW && y >= searchY && y < searchY+searchH
}

// clickSearch trata um clique no campo e informa se (x, y) está nele. Não é preciso clicar para buscar:
// digitar sempre busca.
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

// typed acrescenta à busca o que foi digitado. Digitar com o foco nos botões volta para a lista.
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
		drawTextAt(screen, "Buscar por música ou artista", s.fonts.Header, ColorUpcoming, searchX+optionPadding, middle, text.AlignStart, text.AlignCenter)
		return
	}
	vector.StrokeRect(screen, searchX, searchY, searchW, searchH, 2, ColorCurrent, false)
	query := tailToWidth(s.query+"_", s.fonts.Header, searchW-searchClearW-2*optionPadding)
	drawTextAt(screen, query, s.fonts.Header, ColorCurrent, searchX+optionPadding, middle, text.AlignStart, text.AlignCenter)
	drawTextAt(screen, "×", s.fonts.Preview, ColorSung, searchX+searchW-searchClearW/2, middle, text.AlignCenter, text.AlignCenter)
}
