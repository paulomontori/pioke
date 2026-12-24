package gui

import (
	"fmt"
	"slices"

	"pioke/pkg/playback"
	"pioke/pkg/scoring"
	"pioke/pkg/synth"
	"pioke/pkg/voice"
)

const (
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
	Videos     bool // e vídeos curtos

	Waves bool // a melodia aparece na tela em ondas, e não em barras

	Effect      voice.Effect // na voz que volta pela caixa de som
	VoiceVolume int          // em porcentagem
	VoiceOutput string       // nome da saída de som da voz; vazio = a padrão
	Outputs     []string     // as que o computador tem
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

// needsRestart informa se passar de before para s só vale recomeçando a música que está tocando.
func (s Settings) needsRestart(before Settings) bool {
	return s.apply(playback.Options{}) != before.apply(playback.Options{})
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

// effects são os efeitos na voz, na ordem em que a tela os alterna.
var effects = []struct {
	effect voice.Effect
	label  string
	hint   string
}{
	{voice.Off, "Sem retorno", "A sua voz não sai pela caixa de som."},
	{voice.Reverb, "Reverb", "A voz sai pela caixa de som com eco de palco."},
	{voice.Chorus, "Chorus", "A voz sai encorpada, como se fossem várias."},
	{voice.Tuned, "Afinada", "Puxa a voz para a nota certa da música, sem dar na cara."},
	{voice.Autotune, "Autotune", "Gruda a voz na nota, com aquele som robótico."},
}

func effectIndex(e voice.Effect) int {
	for i, o := range effects {
		if o.effect == e {
			return i
		}
	}
	return 0
}

const (
	minVoiceVolume  = 20
	maxVoiceVolume  = 200
	voiceVolumeStep = 20
)

// Opções que também mudam por atalho com a música tocando.
const (
	optionTone   = "Tom"
	optionSpeed  = "Velocidade"
	optionEffect = "Efeito na voz"
)

// option é uma linha do menu: como mostrar o valor atual e mudar para o próximo (step 1) ou o anterior
// (step -1), dando a volta nas pontas.
type option struct {
	section string // título acima da linha, quando começa um grupo
	label   string
	value   func(Settings) string
	change  func(s *Settings, step int)
	hint    func(Settings) string
	// active diz se o ajuste faz diferença com as outras escolhas; nil = sempre.
	active func(Settings) bool
}

func always(hint string) func(Settings) string { return func(Settings) string { return hint } }

var options = []option{
	{
		section: "Música",
		label:   optionTone,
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
		hint: always("Mais baixo ou mais alto, para caber na voz de quem canta."),
	},
	{
		label:  optionSpeed,
		value:  func(s Settings) string { return fmt.Sprintf("%d%%", s.Speed) },
		change: func(s *Settings, step int) { s.Speed = nextSpeed(s.Speed, step) },
		hint:   always("Abaixo de 100%, a nota não conta como recorde."),
	},
	{
		label: "Timbre",
		value: func(s Settings) string { return timbreLabel(s.Timbre) },
		change: func(s *Settings, step int) {
			s.Timbre = cycle(synth.Timbres, slices.Index(synth.Timbres, s.Timbre), step)
		},
		hint: always("Como a música soa."),
	},
	{
		label:  "Melodia guia",
		value:  func(s Settings) string { return guideLevels[guideIndex(s.Guide)].label },
		change: func(s *Settings, step int) { s.Guide = cycle(guideLevels, guideIndex(s.Guide), step).volume },
		hint:   always("O instrumento que toca a melodia junto com quem canta."),
	},
	{
		section: "Voz",
		label:   optionEffect,
		value:   func(s Settings) string { return effects[effectIndex(s.Effect)].label },
		change:  func(s *Settings, step int) { s.Effect = cycle(effects, effectIndex(s.Effect), step).effect },
		hint:    func(s Settings) string { return effects[effectIndex(s.Effect)].hint },
	},
	{
		label: "Volume da voz",
		value: func(s Settings) string { return fmt.Sprintf("%d%%", s.VoiceVolume) },
		change: func(s *Settings, step int) {
			s.VoiceVolume += step * voiceVolumeStep
			if s.VoiceVolume > maxVoiceVolume {
				s.VoiceVolume = minVoiceVolume
			} else if s.VoiceVolume < minVoiceVolume {
				s.VoiceVolume = maxVoiceVolume
			}
		},
		hint:   always("Se apitar, abaixe ou afaste o microfone da caixa de som."),
		active: func(s Settings) bool { return s.Effect != voice.Off },
	},
	{
		label: "Saída da voz",
		value: func(s Settings) string { return either(s.VoiceOutput == "", "Padrão", s.VoiceOutput) },
		change: func(s *Settings, step int) {
			outputs := append([]string{""}, s.Outputs...)
			s.VoiceOutput = cycle(outputs, max(slices.Index(outputs, s.VoiceOutput), 0), step)
		},
		hint:   always("Se a voz atrasa na TV, escolha a caixa do computador."),
		active: func(s Settings) bool { return s.Effect != voice.Off },
	},
	{
		section: "Nota",
		label:   "Dar nota",
		value:   func(s Settings) string { return either(s.Record, "Sim", "Não") },
		change:  func(s *Settings, _ int) { s.Record = !s.Record },
		hint:    always("Mostra as notas e a sua voz na tela, e avalia no fim."),
	},
	{
		label:  "Nível",
		value:  func(s Settings) string { return levels[levelIndex(s.Preset)].label },
		change: func(s *Settings, step int) { s.Preset = cycle(levels, levelIndex(s.Preset), step).preset },
		hint: func(s Settings) string {
			return [...]string{"Perdoa quase dois semitons de erro.", "Pede afinação, mas perdoa escorregões.", "Só vai bem quem acerta a nota e o tempo."}[levelIndex(s.Preset)]
		},
		active: func(s Settings) bool { return s.Record },
	},
	{
		label:  "Melodia na tela",
		value:  func(s Settings) string { return either(s.Waves, "Ondas", "Barras") },
		change: func(s *Settings, _ int) { s.Waves = !s.Waves },
		hint:   always("O desenho das notas que você precisa cantar."),
		active: func(s Settings) bool { return s.Record },
	},
	{
		section: "Lista e plateia",
		label:   "Músicas",
		value:   func(s Settings) string { return either(s.LyricsOnly, "Com letra", "Todas") },
		change:  func(s *Settings, _ int) { s.LyricsOnly = !s.LyricsOnly },
		hint:    always("Quais aparecem na lista."),
	},
	{
		label:  "Celulares",
		value:  func(s Settings) string { return either(s.Party, "Sim", "Não") },
		change: func(s *Settings, _ int) { s.Party = !s.Party },
		hint:   always("Pedidos de música, emojis e comandos pelo celular."),
	},
	{
		label:  "Vídeos da plateia",
		value:  func(s Settings) string { return either(s.Videos, "Sim", "Não") },
		change: func(s *Settings, _ int) { s.Videos = !s.Videos },
		hint:   always("Vídeos de até 4 segundos, sem som. Delete tira o que está na tela."),
		active: func(s Settings) bool { return s.Party },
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
