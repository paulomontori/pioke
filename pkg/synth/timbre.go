package synth

import (
	"slices"

	"pioke/pkg/i18n"
	"pioke/pkg/model"
)

// Timbre selects which synthesis engine RenderSongWithTimbre uses for a song.
type Timbre string

const (
	// TimbreReal plays samples of recorded instruments (see pkg/soundfont), with percussion and the
	// dynamics of the score. It is the default timbre.
	TimbreReal Timbre = "real"
	// TimbreAdditive is additive synthesis (fundamental + harmonics, see HarmonicAmplitudes):
	// lighter, for modest devices.
	TimbreAdditive Timbre = "additive"
	// TimbreKarplus is Karplus-Strong (plucked string): each note plucks its own string from
	// scratch, without inheriting the phase of the previous note.
	TimbreKarplus Timbre = "karplus"
)

// Timbres lists the valid values of Timbre, in the order they should appear in the UI/CLI help.
var Timbres = []Timbre{TimbreReal, TimbreAdditive, TimbreKarplus}

// ParseTimbre converts a string (e.g. from a command line flag) to a Timbre, with TimbreReal as the
// default when empty. It returns an error if the value is not recognized.
func ParseTimbre(s string) (Timbre, error) {
	if s == "" {
		return TimbreReal, nil
	}
	t := Timbre(s)
	if slices.Contains(Timbres, t) {
		return t, nil
	}
	return "", i18n.Errorf("unknown timbre: %q (options: %v)", s, Timbres)
}

// RenderSongWithTimbre synthesizes the whole song (melody + accompaniment) with the chosen timbre.
func RenderSongWithTimbre(s *model.Karaoke, timbre Timbre) []byte { return RenderSongMix(s, timbre, 1) }

// RenderSongMix is RenderSongWithTimbre with the volume of the guide melody, from 0 (no guide) to
// 1; the accompaniment does not change.
func RenderSongMix(s *model.Karaoke, timbre Timbre, guideGain float64) []byte {
	return StreamSong(s, timbre, guideGain).Bytes()
}

// HarmonicAmplitudes defines the additive timbre used by RenderSequence: each element is the weight
// (relative amplitude) of the harmonic at its position. Index 0 is the fundamental (1×f), index 1
// is the 2nd harmonic (2×f), index 2 the 3rd (3×f), and so on. The number of harmonics is simply
// the length of the slice.
//
// The values below approximate the timbre of a plucked string (guitar/cavaquinho): strong low
// harmonics that decay progressively, instead of the pure fundamental (which sounds like an
// electronic beep). They do not have to add up to 1 or follow any particular formula:
// RenderSequence normalizes each note by the sum of the weights that are actually audible, so the
// final amplitude never clips, whatever combination is chosen here.
//
// To adjust the timbre, edit this slice directly:
//   - Fewer harmonics (e.g. only 2-3) or a faster decay => a "rounder"/duller sound,
//     closer to a pure fundamental.
//   - More harmonics or a slower decay => a brighter/more metallic sound.
//   - Zeroing specific even/odd harmonics changes the character of the timbre (e.g. only the odd
//     ones are more like a clarinet; the full series is more like a string).
var HarmonicAmplitudes = []float64{1.0, 0.55, 0.3, 0.18, 0.1, 0.05}
