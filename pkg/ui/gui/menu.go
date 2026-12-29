package gui

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"pioke/pkg/i18n"
)

const (
	// The menu leaves the QR code corner free.
	menuX        = 200
	menuY        = 16
	menuW        = 800
	menuH        = screenHeight - 2*menuY
	menuPadding  = 28
	menuRowsY    = menuY + 58
	menuRowH     = 31
	menuSectionH = 27
	menuValueW   = 330 // with the arrows
	menuArrowW   = 40
	menuCloseW   = 110
)

// Menu is the settings, opened over the list or the song. Everything can be reached with just the
// arrows and OK.
type Menu struct {
	open   bool
	row    int
	before Settings // the ones from when it opened
	alert  string   // notice in place of the explanation, such as a microphone error

	mouseX, mouseY int
}

func (m *Menu) show(s Settings) {
	m.open, m.before = true, s
	m.mouseX, m.mouseY = ebiten.CursorPosition()
}

// menuRowY returns where row i starts.
func menuRowY(i int) int {
	y := menuRowsY + i*menuRowH
	for _, opt := range options[:i+1] {
		if opt.section != "" {
			y += menuSectionH
		}
	}
	return y
}

// navigate applies a key. change changes the focused option; navBack closes the menu.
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

// pointAt handles the mouse at (x, y); step is 1 for the left button, -1 for the right one and 0
// without a click.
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
	drawTextAt(screen, i18n.T("Settings"), fonts.Preview, ColorSung, left, menuY+34, text.AlignStart, text.AlignCenter)
	drawTextAt(screen, i18n.T("Esc close"), fonts.Small, ColorProgressText, right, menuY+34, text.AlignEnd, text.AlignCenter)

	for i, opt := range options {
		y := menuRowY(i)
		if opt.section != "" {
			drawTextAt(screen, i18n.T(opt.section), fonts.Small, ColorProgressFill, left, float64(y)-menuSectionH/2+3, text.AlignStart, text.AlignCenter)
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
		drawTextAt(screen, i18n.T(opt.label), fonts.Header, label, left, middle, text.AlignStart, text.AlignCenter)
		drawTextAt(screen, truncateToWidth(opt.value(s), fonts.Header, menuValueW-2*menuArrowW), fonts.Header, value, right-menuValueW/2, middle, text.AlignCenter, text.AlignCenter)
	}

	hint, col := options[m.row].hint(s), ColorProgressText
	if active := options[m.row].active; active != nil && !active(s) {
		hint = i18n.T(menuInactiveHint[options[m.row].label])
	}
	if m.alert != "" {
		hint, col = m.alert, ColorWeak
	}
	drawTextAt(screen, truncateToWidth(hint, fonts.Header, menuW-2*menuPadding), fonts.Header, col, left, menuY+menuH-28, text.AlignStart, text.AlignCenter)
}

// menuInactiveHint explains why an option makes no difference now.
var menuInactiveHint = map[string]string{
	"Voice volume":     i18n.N("Choose a voice effect first."),
	"Voice output":     i18n.N("Choose a voice effect first."),
	"Difficulty":       i18n.N("Only matters when Score my singing is Yes."),
	"On-screen melody": i18n.N("Only appears when Score my singing is Yes."),
	"Audience videos":  i18n.N("Only matters when Phones is Yes."),
}
