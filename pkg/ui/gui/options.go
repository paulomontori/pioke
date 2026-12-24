package gui

import (
	"fmt"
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
	optionH       = 62
	optionGap     = 8
	optionPadding = 12

	// Os ajustes de tom e velocidade da tela, mais estreitos que os da linha de comando (ver
	// playback.MaxTranspose) para dar a volta em poucos toques.
	maxTranspose = 6
	speedStep    = 10
)

// Settings são as escolhas de quem canta, ajustáveis na tela de seleção.
type Settings struct {
	Timbre synth.Timbre
	Record bool
	Guide  int // volume da melodia guia, de 0 (desligada) a 100
	Preset scoring.ScoringPreset

	Transpose int // em semitons
	Speed     int // em porcentagem da original

	LyricsOnly bool // a lista só mostra músicas com letra
	ByArtist   bool // a lista agrupa as músicas por artista
	Party      bool // a plateia pede músicas e manda emojis pelo celular
}

// apply copia as escolhas para as opções de reprodução.
func (s Settings) apply(opts playback.Options) playback.Options {
	opts.Timbre = s.Timbre
	opts.Record = s.Record
	opts.NoGuide = s.Guide == 0
	opts.GuideVolume = s.Guide
	opts.Transpose = s.Transpose
	opts.Speed = s.Speed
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

// guideLevels são os volumes da melodia guia que a tela alterna.
var guideLevels = []struct {
	volume int
	label  string
}{
	{0, "Desligada"},
	{35, "Baixa"},
	{100, "Alta"},
}

// guideIndex retorna o nível mais próximo de volume; só 0 é desligada.
func guideIndex(volume int) int {
	switch {
	case volume <= 0:
		return 0
	case volume < 70:
		return 1
	default:
		return 2
	}
}

const optionView = "Ver por:"

// Opções que também podem mudar com a música tocando.
const (
	optionTone  = "TOM"
	optionSpeed = "VELOCIDADE"
)

// option é um ajuste da barra de opções: como mostrar o valor atual e mudar para o próximo (step 1) ou o
// anterior (step -1), dando a volta nas pontas.
type option struct {
	label  string
	width  int
	value  func(Settings) string
	change func(s *Settings, step int)
	// active diz se o ajuste faz diferença com as outras escolhas; nil = sempre.
	active func(Settings) bool
	// beside põe a opção ao lado da busca, numa linha só, e não na barra do topo.
	beside bool
}

var options = []option{
	{
		label:  "MÚSICAS",
		width:  124,
		value:  func(s Settings) string { return either(s.LyricsOnly, "Com letra", "Todas") },
		change: func(s *Settings, _ int) { s.LyricsOnly = !s.LyricsOnly },
	},
	{
		label: optionTone,
		width: 112,
		value: func(s Settings) string {
			if s.Transpose == 0 {
				return "Original"
			}
			return fmt.Sprintf("%+d", s.Transpose)
		},
		change: func(s *Settings, step int) {
			s.Transpose += step
			if s.Transpose > maxTranspose {
				s.Transpose = -maxTranspose
			} else if s.Transpose < -maxTranspose {
				s.Transpose = maxTranspose
			}
		},
	},
	{
		label:  optionSpeed,
		width:  134,
		value:  func(s Settings) string { return fmt.Sprintf("%d%%", s.Speed) },
		change: func(s *Settings, step int) { s.Speed = nextSpeed(s.Speed, step) },
	},
	{
		label: "TIMBRE",
		width: 156,
		value: func(s Settings) string { return timbreLabel(s.Timbre) },
		change: func(s *Settings, step int) {
			s.Timbre = cycle(synth.Timbres, slices.Index(synth.Timbres, s.Timbre), step)
		},
	},
	{
		label:  "MELODIA GUIA",
		width:  148,
		value:  func(s Settings) string { return guideLevels[guideIndex(s.Guide)].label },
		change: func(s *Settings, step int) { s.Guide = cycle(guideLevels, guideIndex(s.Guide), step).volume },
	},
	{
		label:  "DAR NOTA",
		width:  112,
		value:  func(s Settings) string { return either(s.Record, "Sim", "Não") },
		change: func(s *Settings, _ int) { s.Record = !s.Record },
	},
	{
		label:  "NÍVEL",
		width:  92,
		value:  func(s Settings) string { return levels[levelIndex(s.Preset)].label },
		change: func(s *Settings, step int) { s.Preset = cycle(levels, levelIndex(s.Preset), step).preset },
		active: func(s Settings) bool { return s.Record },
	},
	{
		label:  optionView,
		width:  210,
		value:  func(s Settings) string { return either(s.ByArtist, "Artista", "Música") },
		change: func(s *Settings, _ int) { s.ByArtist = !s.ByArtist },
		beside: true,
	},
	{
		label:  "Celulares:",
		width:  182,
		value:  func(s Settings) string { return either(s.Party, "Sim", "Não") },
		change: func(s *Settings, _ int) { s.Party = !s.Party },
		beside: true,
	},
}

// cycle retorna o item a step posições de i, dando a volta nas pontas.
func cycle[T any](items []T, i, step int) T {
	return items[((i+step)%len(items)+len(items))%len(items)]
}

// nextSpeed passa para o próximo múltiplo de speedStep: a linha de comando aceita qualquer valor.
func nextSpeed(speed, step int) int {
	switch {
	case step > 0:
		speed = (speed/speedStep + 1) * speedStep
	default:
		speed = (speed - 1) / speedStep * speedStep
	}
	if speed > playback.MaxSpeed {
		return playback.MinSpeed
	}
	if speed < playback.MinSpeed {
		return playback.MaxSpeed
	}
	return speed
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

// optionBox retorna a área da opção i. A barra do topo fica alinhada à direita.
func optionBox(i int) (x, y, w, h int) {
	w = options[i].width
	if options[i].beside {
		x = searchX + searchW + optionGap
		for _, opt := range options[:i] {
			if opt.beside {
				x += opt.width + optionGap
			}
		}
		return x, searchY, w, searchH
	}
	x = optionsRight + optionGap
	for _, opt := range options[i:] {
		if !opt.beside {
			x -= opt.width + optionGap
		}
	}
	return x, optionsY, w, optionH
}

// optionAt retorna o índice da opção em (x, y), ou -1.
func optionAt(x, y int) int {
	for i := range options {
		if ox, oy, w, h := optionBox(i); x >= ox && x < ox+w && y >= oy && y < oy+h {
			return i
		}
	}
	return -1
}

// drawOptions desenha as opções; focused é a que está em foco, ou -1.
func drawOptions(screen *ebiten.Image, fonts *Fonts, settings Settings, focused int) {
	for i, opt := range options {
		bx, by, bw, bh := optionBox(i)
		x, y, w, h := float32(bx), float32(by), float32(bw), float32(bh)
		vector.FillRect(screen, x, y, w, h, ColorOptionBG, false)

		valueColor := ColorSung
		if opt.active != nil && !opt.active(settings) {
			valueColor = ColorUpcoming
		}
		if i == focused {
			vector.StrokeRect(screen, x, y, w, h, 3, ColorCurrent, false)
			valueColor = ColorCurrent
		}
		textX, top := float64(x)+optionPadding, float64(y)
		if opt.beside {
			middle := top + float64(h)/2
			drawTextAt(screen, opt.label, fonts.Small, ColorProgressText, textX, middle, text.AlignStart, text.AlignCenter)
			drawTextAt(screen, opt.value(settings), fonts.Header, valueColor, float64(x+w)-optionPadding, middle, text.AlignEnd, text.AlignCenter)
			continue
		}
		drawTextAt(screen, opt.label, fonts.Small, ColorProgressText, textX, top+9, text.AlignStart, text.AlignStart)
		drawTextAt(screen, opt.value(settings), fonts.Header, valueColor, textX, top+30, text.AlignStart, text.AlignStart)
	}
}
