package gui

import (
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"pioke/pkg/playback"
	"pioke/pkg/scoring"
	"pioke/pkg/synth"
)

const (
	optionsY      = 26
	optionsRight  = screenWidth - sidePadding
	optionW       = 170
	optionH       = 62
	optionGap     = 12
	optionPadding = 14
)

// Settings são as escolhas de quem canta, ajustáveis na tela de seleção.
type Settings struct {
	Timbre synth.Timbre
	Record bool
	Guide  bool
	Preset scoring.ScoringPreset
}

// apply copia as escolhas para as opções de reprodução.
func (s Settings) apply(opts playback.Options) playback.Options {
	opts.Timbre = s.Timbre
	opts.Record = s.Record
	opts.NoGuide = !s.Guide
	return opts
}

// levels são os níveis de dificuldade, na ordem em que a tela os alterna.
var levels = []struct {
	preset scoring.ScoringPreset
	label  string
}{
	{scoring.PresetEasy, "Fácil"},
	{scoring.PresetMedium, "Médio"},
	{scoring.PresetHard, "Difícil"},
}

// option é um ajuste da barra de opções: como mostrar o valor atual e passar para o próximo.
type option struct {
	label string
	value func(Settings) string
	next  func(*Settings)
	// active diz se o ajuste faz diferença com as outras escolhas; nil = sempre.
	active func(Settings) bool
}

var options = []option{
	{
		label: "TIMBRE",
		value: func(s Settings) string { return timbreLabel(s.Timbre) },
		next: func(s *Settings) {
			s.Timbre = synth.Timbres[(slices.Index(synth.Timbres, s.Timbre)+1)%len(synth.Timbres)]
		},
	},
	{
		label: "MELODIA GUIA",
		value: func(s Settings) string { return either(s.Guide, "Ligada", "Desligada") },
		next:  func(s *Settings) { s.Guide = !s.Guide },
	},
	{
		label: "DAR NOTA",
		value: func(s Settings) string { return either(s.Record, "Sim", "Não") },
		next:  func(s *Settings) { s.Record = !s.Record },
	},
	{
		label: "NÍVEL",
		value: func(s Settings) string { return levels[levelIndex(s.Preset)].label },
		next: func(s *Settings) {
			s.Preset = levels[(levelIndex(s.Preset)+1)%len(levels)].preset
		},
		active: func(s Settings) bool { return s.Record },
	},
}

func levelIndex(p scoring.ScoringPreset) int {
	for i, l := range levels {
		if l.preset.Name == p.Name {
			return i
		}
	}
	return 0
}

func either(v bool, yes, no string) string {
	if v {
		return yes
	}
	return no
}

// timbreLabel traduz um synth.Timbre pro nome exibido na tela.
func timbreLabel(t synth.Timbre) string {
	switch t {
	case synth.TimbreReal:
		return "Instrumentos"
	case synth.TimbreKarplus:
		return "Corda simples"
	default:
		return "Sintetizador"
	}
}

// optionX retorna a posição horizontal da opção i; a barra fica alinhada à direita.
func optionX(i int) int {
	return optionsRight - (len(options)-i)*(optionW+optionGap) + optionGap
}

// optionAt retorna o índice da opção em (x, y), ou -1.
func optionAt(x, y int) int {
	if y < optionsY || y >= optionsY+optionH {
		return -1
	}
	for i := range options {
		if left := optionX(i); x >= left && x < left+optionW {
			return i
		}
	}
	return -1
}

// drawOptions desenha a barra de opções; focused é a opção em foco, ou -1.
func drawOptions(screen *ebiten.Image, fonts *Fonts, settings Settings, focused int) {
	for i, opt := range options {
		x := float32(optionX(i))
		vector.FillRect(screen, x, optionsY, optionW, optionH, ColorOptionBG, false)

		valueColor := ColorSung
		if opt.active != nil && !opt.active(settings) {
			valueColor = ColorUpcoming
		}
		if i == focused {
			vector.StrokeRect(screen, x, optionsY, optionW, optionH, 3, ColorCurrent, false)
			valueColor = ColorCurrent
		}
		textX := float64(x) + optionPadding
		drawTextAt(screen, opt.label, fonts.Small, ColorProgressText, textX, optionsY+9, text.AlignStart, text.AlignStart)
		drawTextAt(screen, opt.value(settings), fonts.Header, valueColor, textX, optionsY+30, text.AlignStart, text.AlignStart)
	}
}
