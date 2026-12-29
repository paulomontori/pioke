package gui

import (
	"fmt"
	"slices"

	"pioke/pkg/i18n"
	"pioke/pkg/playback"
	"pioke/pkg/scoring"
	"pioke/pkg/synth"
	"pioke/pkg/voice"
)

const (
	optionPadding = 12

	// The screen's key and speed settings, narrower than the command line's (see
	// playback.MaxTranspose) so that a few taps go all the way around.
	maxTranspose = 6
	speedStep    = 10
)

// Settings are the singer's choices, adjustable on the selection screen.
type Settings struct {
	Timbre synth.Timbre
	Record bool
	Guide  int // guide melody volume, from 0 (off) to 100
	Preset scoring.ScoringPreset

	Transpose int // in semitones
	Speed     int // as a percentage of the original

	LyricsOnly bool // the list only shows songs with lyrics
	ByArtist   bool // the list groups the songs by artist
	Party      bool // the audience requests songs and sends emojis from their phones
	Videos     bool // and short videos

	Language i18n.Lang

	Waves bool // the melody appears on screen as waves, not bars

	Effect      voice.Effect // on the voice played back through the speakers
	VoiceVolume int          // as a percentage
	VoiceOutput string       // name of the voice's sound output; empty = the default
	Outputs     []string     // the ones the computer has
}

// apply copies the choices to the playback options.
func (s Settings) apply(opts playback.Options) playback.Options {
	opts.Timbre = s.Timbre
	opts.Record = s.Record
	opts.NoGuide = s.Guide == 0
	opts.GuideVolume = s.Guide
	opts.Transpose = s.Transpose
	opts.Speed = s.Speed
	return opts
}

// needsRestart tells whether going from before to s only takes effect by restarting the song that
// is playing.
func (s Settings) needsRestart(before Settings) bool {
	return s.apply(playback.Options{}) != before.apply(playback.Options{})
}

// levels are the difficulty levels, in the order the screen goes through them.
var levels = []struct {
	preset scoring.ScoringPreset
	label  string
}{
	{scoring.PresetEasy, i18n.N("Easy")},
	{scoring.PresetMedium, i18n.N("Medium")},
	{scoring.PresetHard, i18n.N("Hard")},
}

// guideLevels are the guide melody volumes the screen goes through.
var guideLevels = []struct {
	volume int
	label  string
}{
	{0, i18n.N("Off")},
	{35, i18n.N("Low")},
	{100, i18n.N("High")},
}

// guideIndex returns the level closest to volume; only 0 is off.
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

// effects are the voice effects, in the order the screen goes through them.
var effects = []struct {
	effect voice.Effect
	label  string
	hint   string
}{
	{voice.Off, i18n.N("Not played"), i18n.N("Your voice does not come out of the speakers.")},
	{voice.Reverb, i18n.N("Reverb"), i18n.N("Your voice comes out of the speakers with a stage echo.")},
	{voice.Chorus, i18n.N("Chorus"), i18n.N("Your voice comes out fuller, as if it were several.")},
	{voice.Tuned, i18n.N("In tune"), i18n.N("Gently pulls your voice to the right note of the song.")},
	{voice.Autotune, i18n.N("Autotune"), i18n.N("Snaps your voice to the note, with that robotic sound.")},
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

// Options that can also be changed by a shortcut while the song plays.
var (
	optionTone   = i18n.N("Key")
	optionSpeed  = i18n.N("Speed")
	optionEffect = i18n.N("Voice effect")
)

// option is a menu row: how to show the current value and change to the next (step 1) or the
// previous one (step -1), wrapping around at the ends. The texts are in English and are translated
// when shown.
type option struct {
	section string // title above the row, when it starts a group
	label   string
	value   func(Settings) string
	change  func(s *Settings, step int)
	hint    func(Settings) string
	// active tells whether the setting makes a difference given the other choices; nil = always.
	active func(Settings) bool
}

func always(hint string) func(Settings) string {
	return func(Settings) string { return i18n.T(hint) }
}

var options = []option{
	{
		section: i18n.N("Song"),
		label:   optionTone,
		value: func(s Settings) string {
			if s.Transpose == 0 {
				return i18n.T("Original")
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
		hint: always(i18n.N("Lower or higher, to suit the singer's voice.")),
	},
	{
		label:  optionSpeed,
		value:  func(s Settings) string { return fmt.Sprintf("%d%%", s.Speed) },
		change: func(s *Settings, step int) { s.Speed = nextSpeed(s.Speed, step) },
		hint:   always(i18n.N("Below 100%, the score does not count as a record.")),
	},
	{
		label: i18n.N("Timbre"),
		value: func(s Settings) string { return timbreLabel(s.Timbre) },
		change: func(s *Settings, step int) {
			s.Timbre = cycle(synth.Timbres, slices.Index(synth.Timbres, s.Timbre), step)
		},
		hint: always(i18n.N("How the song sounds.")),
	},
	{
		label:  i18n.N("Guide melody"),
		value:  func(s Settings) string { return i18n.T(guideLevels[guideIndex(s.Guide)].label) },
		change: func(s *Settings, step int) { s.Guide = cycle(guideLevels, guideIndex(s.Guide), step).volume },
		hint:   always(i18n.N("The instrument that plays the melody along with the singer.")),
	},
	{
		section: i18n.N("Voice"),
		label:   optionEffect,
		value:   func(s Settings) string { return i18n.T(effects[effectIndex(s.Effect)].label) },
		change:  func(s *Settings, step int) { s.Effect = cycle(effects, effectIndex(s.Effect), step).effect },
		hint:    func(s Settings) string { return i18n.T(effects[effectIndex(s.Effect)].hint) },
	},
	{
		label: i18n.N("Voice volume"),
		value: func(s Settings) string { return fmt.Sprintf("%d%%", s.VoiceVolume) },
		change: func(s *Settings, step int) {
			s.VoiceVolume += step * voiceVolumeStep
			if s.VoiceVolume > maxVoiceVolume {
				s.VoiceVolume = minVoiceVolume
			} else if s.VoiceVolume < minVoiceVolume {
				s.VoiceVolume = maxVoiceVolume
			}
		},
		hint:   always(i18n.N("If it squeals, turn it down or move the microphone away from the speakers.")),
		active: func(s Settings) bool { return s.Effect != voice.Off },
	},
	{
		label: i18n.N("Voice output"),
		value: func(s Settings) string { return either(s.VoiceOutput == "", i18n.T("Default"), s.VoiceOutput) },
		change: func(s *Settings, step int) {
			outputs := append([]string{""}, s.Outputs...)
			s.VoiceOutput = cycle(outputs, max(slices.Index(outputs, s.VoiceOutput), 0), step)
		},
		hint:   always(i18n.N("If the voice lags on the TV, choose the computer's speakers.")),
		active: func(s Settings) bool { return s.Effect != voice.Off },
	},
	{
		section: i18n.N("Score"),
		label:   i18n.N("Score my singing"),
		value:   func(s Settings) string { return either(s.Record, i18n.T("Yes"), i18n.T("No")) },
		change:  func(s *Settings, _ int) { s.Record = !s.Record },
		hint:    always(i18n.N("Shows the notes and your voice on screen, and rates you at the end.")),
	},
	{
		label:  i18n.N("Difficulty"),
		value:  func(s Settings) string { return i18n.T(levels[levelIndex(s.Preset)].label) },
		change: func(s *Settings, step int) { s.Preset = cycle(levels, levelIndex(s.Preset), step).preset },
		hint: func(s Settings) string {
			return i18n.T([...]string{i18n.N("Forgives being almost two semitones off."), i18n.N("Asks for good pitch, but forgives slips."), i18n.N("Only those who hit both the note and the timing do well.")}[levelIndex(s.Preset)])
		},
		active: func(s Settings) bool { return s.Record },
	},
	{
		label:  i18n.N("On-screen melody"),
		value:  func(s Settings) string { return either(s.Waves, i18n.T("Waves"), i18n.T("Bars")) },
		change: func(s *Settings, _ int) { s.Waves = !s.Waves },
		hint:   always(i18n.N("How the notes you have to sing are drawn.")),
		active: func(s Settings) bool { return s.Record },
	},
	{
		section: i18n.N("List, audience and language"),
		label:   i18n.N("Songs"),
		value:   func(s Settings) string { return either(s.LyricsOnly, i18n.T("With lyrics"), i18n.T("All")) },
		change:  func(s *Settings, _ int) { s.LyricsOnly = !s.LyricsOnly },
		hint:    always(i18n.N("Which ones appear in the list.")),
	},
	{
		label:  i18n.N("Phones"),
		value:  func(s Settings) string { return either(s.Party, i18n.T("Yes"), i18n.T("No")) },
		change: func(s *Settings, _ int) { s.Party = !s.Party },
		hint:   always(i18n.N("Song requests, emojis and commands from phones.")),
	},
	{
		label:  i18n.N("Audience videos"),
		value:  func(s Settings) string { return either(s.Videos, i18n.T("Yes"), i18n.T("No")) },
		change: func(s *Settings, _ int) { s.Videos = !s.Videos },
		hint:   always(i18n.N("Videos of up to 4 seconds, no sound. Delete removes the one on screen.")),
		active: func(s Settings) bool { return s.Party },
	},
	{
		label: i18n.N("Language (Idioma)"),
		value: func(s Settings) string { return s.Language.Name() },
		change: func(s *Settings, step int) {
			s.Language = cycle(i18n.Langs, slices.Index(i18n.Langs, s.Language), step)
		},
		hint: always(i18n.N("Of this screen and of the phones' page.")),
	},
}

// cycle returns the item step positions from i, wrapping around at the ends.
func cycle[T any](items []T, i, step int) T {
	return items[((i+step)%len(items)+len(items))%len(items)]
}

// nextSpeed goes to the next multiple of speedStep: the command line accepts any value.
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

// timbreLabel turns a synth.Timbre into the name shown on screen.
func timbreLabel(t synth.Timbre) string {
	switch t {
	case synth.TimbreReal:
		return i18n.T("Instruments")
	case synth.TimbreKarplus:
		return i18n.T("Simple string")
	default:
		return i18n.T("Synthesizer")
	}
}
