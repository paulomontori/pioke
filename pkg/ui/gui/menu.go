package gui

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	// O menu deixa livre o canto do QR code.
	menuX        = 200
	menuY        = 16
	menuW        = 800
	menuH        = screenHeight - 2*menuY
	menuPadding  = 28
	menuRowsY    = menuY + 58
	menuRowH     = 34
	menuSectionH = 30
	menuValueW   = 330 // com as setas
	menuArrowW   = 40
	menuCloseW   = 110
)

// Menu são as configurações, abertas por cima da lista ou da música. Tudo se alcança só com setas e OK.
type Menu struct {
	open   bool
	row    int
	before Settings // as de quando abriu
	alert  string   // aviso no lugar da explicação, como um erro do microfone

	mouseX, mouseY int
}

func (m *Menu) show(s Settings) {
	m.open, m.before = true, s
	m.mouseX, m.mouseY = ebiten.CursorPosition()
}

// menuRowY retorna onde começa a linha i.
func menuRowY(i int) int {
	y := menuRowsY + i*menuRowH
	for _, opt := range options[:i+1] {
		if opt.section != "" {
			y += menuSectionH
		}
	}
	return y
}

// navigate aplica uma tecla. change muda a opção em foco; o menu se fecha com navBack.
func (m *Menu) navigate(key navKey, change func(row, step int)) {
	switch key {
	case navUp:
		m.row = (m.row + len(options) - 1) % len(options)
	case navDown:
		m.row = (m.row + 1) % len(options)
	case navLeft, navPrevious:
		change(m.row, -1)
	case navRight, navConfirm:
		change(m.row, 1)
	case navBack:
		m.open = false
	}
}

// pointAt trata o mouse em (x, y); step é 1 para o botão esquerdo, -1 para o direito e 0 sem clique.
func (m *Menu) pointAt(x, y, step int, change func(row, step int)) {
	moved := x != m.mouseX || y != m.mouseY
	m.mouseX, m.mouseY = x, y
	if step == 0 && !moved {
		return
	}
	outside := x < menuX || x >= menuX+menuW || y < menuY || y >= menuY+menuH
	if step != 0 && (outside || y < menuRowsY && x >= menuX+menuW-menuCloseW) {
		m.open = false
		return
	}
	for i := range options {
		if top := menuRowY(i); outside || y < top || y >= top+menuRowH {
			continue
		}
		m.row = i
		if value := menuX + menuW - menuPadding - menuValueW; step == 1 && x >= value && x < value+menuArrowW {
			step = -1
		}
		if step != 0 {
			change(i, step)
		}
	}
}

func (m *Menu) update(change func(row, step int)) {
	for _, key := range inpututil.AppendJustPressedKeys(nil) {
		if nav, ok := navKeys[key]; ok {
			m.navigate(nav, change)
		}
	}
	step := 0
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		step = 1
	} else if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
		step = -1
	}
	x, y := ebiten.CursorPosition()
	m.pointAt(x, y, step, change)
}

func (m *Menu) draw(screen *ebiten.Image, fonts *Fonts, s Settings) {
	vector.FillRect(screen, 0, 0, screenWidth, screenHeight, ColorMenuShade, false)
	vector.FillRect(screen, menuX, menuY, menuW, menuH, ColorBackground, false)
	vector.StrokeRect(screen, menuX, menuY, menuW, menuH, 2, ColorProgressTrack, false)

	const left, right = menuX + menuPadding, menuX + menuW - menuPadding
	drawTextAt(screen, "Configurações", fonts.Preview, ColorSung, left, menuY+34, text.AlignStart, text.AlignCenter)
	drawTextAt(screen, "Esc fechar", fonts.Small, ColorProgressText, right, menuY+34, text.AlignEnd, text.AlignCenter)

	for i, opt := range options {
		y := menuRowY(i)
		if opt.section != "" {
			drawTextAt(screen, opt.section, fonts.Small, ColorProgressFill, left, float64(y)-menuSectionH/2+3, text.AlignStart, text.AlignCenter)
		}
		middle := float64(y) + menuRowH/2
		label, value := ColorHeader, ColorSung
		if opt.active != nil && !opt.active(s) {
			label, value = ColorUpcoming, ColorUpcoming
		}
		if i == m.row {
			vector.FillRect(screen, menuX+12, float32(y), menuW-24, menuRowH, ColorOptionBG, false)
			label, value = ColorSung, ColorCurrent
			drawTextAt(screen, "←", fonts.Header, ColorCurrent, right-menuValueW+menuArrowW/2, middle, text.AlignCenter, text.AlignCenter)
			drawTextAt(screen, "→", fonts.Header, ColorCurrent, right-menuArrowW/2, middle, text.AlignCenter, text.AlignCenter)
		}
		drawTextAt(screen, opt.label, fonts.Header, label, left, middle, text.AlignStart, text.AlignCenter)
		drawTextAt(screen, truncateToWidth(opt.value(s), fonts.Header, menuValueW-2*menuArrowW), fonts.Header, value, right-menuValueW/2, middle, text.AlignCenter, text.AlignCenter)
	}

	hint, col := options[m.row].hint(s), ColorProgressText
	if active := options[m.row].active; active != nil && !active(s) {
		hint = menuInactiveHint[options[m.row].label]
	}
	if m.alert != "" {
		hint, col = m.alert, ColorWeak
	}
	drawTextAt(screen, truncateToWidth(hint, fonts.Header, menuW-2*menuPadding), fonts.Header, col, left, menuY+menuH-28, text.AlignStart, text.AlignCenter)
}

// menuInactiveHint explica por que uma opção não faz diferença agora.
var menuInactiveHint = map[string]string{
	"Volume da voz":     "Escolha antes um efeito na voz.",
	"Saída da voz":      "Escolha antes um efeito na voz.",
	"Nível":             "Só vale com Dar nota em Sim.",
	"Melodia na tela":   "Só aparece com Dar nota em Sim.",
	"Vídeos da plateia": "Só vale com Celulares em Sim.",
}
