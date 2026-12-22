package gui

import (
	"fmt"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"pioke/pkg/song"
)

func longList(n int) *SelectScreen {
	items := make([]song.SongMetadata, n)
	for i := range items {
		items[i] = song.SongMetadata{Title: fmt.Sprintf("Música %03d", i), FilePath: fmt.Sprint(i)}
	}
	return newTestSelectScreen(items)
}

func TestWheelScrollsWithoutWrapping(t *testing.T) {
	s := longList(40)
	const x, y = 100, selectListStartY + 2*rowHeight + 5 // terceira linha
	s.wheel(-1, x, y)
	if s.scrollOffset != wheelRows || s.selected != wheelRows+2 {
		t.Errorf("um passo para baixo: rolou %d, selecionou %d", s.scrollOffset, s.selected)
	}
	s.wheel(-1000, x, y)
	if s.scrollOffset != 40-visibleRows {
		t.Errorf("no fim: rolou %d", s.scrollOffset)
	}
	s.wheel(1000, x, y)
	if s.scrollOffset != 0 || s.selected != 2 {
		t.Errorf("no começo: rolou %d, selecionou %d", s.scrollOffset, s.selected)
	}
	for range 10 { // um touchpad manda passos pequenos
		s.wheel(-0.1, x, y)
	}
	if s.scrollOffset < wheelRows-1 || s.scrollOffset > wheelRows {
		t.Errorf("dez décimos de passo rolaram %d", s.scrollOffset)
	}

	short := longList(3)
	short.wheel(-5, 0, 0)
	if short.scrollOffset != 0 || short.selected != 0 {
		t.Errorf("a lista cabe na tela, não há o que rolar: %d, %d", short.scrollOffset, short.selected)
	}
}

func TestHoldingAcceleratesAndStopsAtTheEnd(t *testing.T) {
	rows := func(from, to int) (n int) {
		for tick := from; tick < to; tick++ {
			n += heldSteps(tick)
		}
		return n
	}
	if n := rows(0, 24); n != 0 {
		t.Errorf("um toque curto já repetiu %d vezes", n)
	}
	first, second, third := rows(24, 84), rows(84, 144), rows(144, 204)
	if first < 5 || second <= first || third <= second {
		t.Errorf("deveria acelerar a cada segundo: %d, %d, %d", first, second, third)
	}

	s := longList(40)
	for tick := range 600 {
		s.glide(heldSteps(tick))
	}
	if s.selected != 39 || s.scrollOffset != 40-visibleRows {
		t.Errorf("deveria parar na última música, e não em %d", s.selected)
	}
	press(s, navDown) // só um toque novo dá a volta
	if s.selected != 0 {
		t.Errorf("um toque novo deveria ir para o início, e não para %d", s.selected)
	}
	s.glide(-5)
	if s.selected != 0 || s.focusedOption != -1 {
		t.Error("segurar para cima deveria parar na primeira música")
	}
}

func TestScrollbar(t *testing.T) {
	s := longList(40)
	const x = scrollX + 5
	s.PointAt(x, listBottom()-5, true)
	if s.pressed != scrollDown || s.selected != 1 {
		t.Errorf("botão ↓: parte %d, música %d", s.pressed, s.selected)
	}
	s.PointAt(x, (selectListStartY+listBottom())/2, true)
	if middle := (40 - visibleRows) / 2; s.pressed != scrollTrack || s.scrollOffset < middle-1 || s.scrollOffset > middle+1 {
		t.Errorf("meio da barra: rolou %d", s.scrollOffset)
	}
	before := s.selected
	if s.PointAt(100, selectListStartY+5, false); s.selected != before {
		t.Error("arrastando a barra, passar sobre a lista não deveria selecionar")
	}
	s.dragTo(0)
	if s.scrollOffset != 0 {
		t.Errorf("arrastada para cima: %d", s.scrollOffset)
	}
	s.dragTo(screenHeight)
	if s.scrollOffset != 40-visibleRows {
		t.Errorf("arrastada para baixo: %d", s.scrollOffset)
	}
	if y, h := s.thumb(); y+h > float64(listBottom()-scrollW)+0.5 {
		t.Errorf("o marcador passou do fim da barra: %.0f", y+h)
	}
	if longList(3).scrollPartAt(x, listBottom()-5) != scrollNone {
		t.Error("sem ter o que rolar, não há barra")
	}
}

func TestSearchBox(t *testing.T) {
	s := longList(40)
	s.focusedOption = 2
	if s.PointAt(searchX+10, searchY+5, true) != actionNone || s.focusedOption != -1 {
		t.Error("clicar na busca deveria tirar o foco das opções")
	}
	s.typed("03", false)
	if len(s.items) != 11 { // 003 e 030 a 039
		t.Errorf("busca achou %d músicas", len(s.items))
	}
	s.typed("", true)
	if s.query != "0" {
		t.Errorf("depois de apagar: %q", s.query)
	}
	s.PointAt(searchX+searchW-5, searchY+5, true)
	if s.query != "" || len(s.items) != 40 {
		t.Errorf("o × deveria limpar a busca: %q", s.query)
	}

	s.focusedOption = 1
	s.typed("-", false)
	if s.query != "" || s.focusedOption != 1 {
		t.Error("nas opções, o - muda o valor em vez de buscar")
	}
	s.typed("a", false)
	if s.query != "a" || s.focusedOption != -1 {
		t.Error("digitar nas opções deveria começar a busca")
	}
}

func TestPlaybackControlsAreClickable(t *testing.T) {
	fonts := NewFonts()
	for _, countdown := range []int{0, 3} {
		boxes := controlBoxes(fonts, countdown > 0, countdown)
		for i, b := range boxes {
			if got := controlAt(boxes, int(b.x+b.w/2), controlsY+5); got != b.control {
				t.Errorf("clique em %q acionou %d", b.label, got)
			}
			if i > 0 && b.x < boxes[i-1].x+boxes[i-1].w-0.01 {
				t.Errorf("%q encosta no anterior", b.label)
			}
		}
		if clock := sidePadding + text.Advance("00:00 / 00:00", fonts.Small); boxes[0].x < clock {
			t.Errorf("os comandos passam por cima do relógio: %.0f", boxes[0].x)
		}
		if controlAt(boxes, 640, 300) != controlNone {
			t.Error("clicar na letra não deveria fazer nada")
		}
	}
}
