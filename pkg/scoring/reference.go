// Package scoring rates the quality of a voice recording (microphone) against the reference melody
// of a PioKe song: pitch, rhythm and coverage. It does not depend on the playback package or change
// the playback of the vocal guide; it only consumes model.Karaoke (already loaded by
// pkg/parser/pkg/song) and the recorded PCM.
package scoring

import (
	"pioke/pkg/model"
	"pioke/pkg/synth"
)

// ReferenceNote is a note of the reference vocal melody, with an absolute time (relative to the
// start of the song, not to the timeline event that contains it).
type ReferenceNote struct {
	StartMS    int64
	DurationMS int64
	Pitch      string // note name, e.g. "C4"
	FreqHz     float64
	Lyric      string // syllable sung on this note, useful for the UI to show which part this is
}

func (n ReferenceNote) EndMS() int64 { return n.StartMS + n.DurationMS }

// ExtractReferenceNotes returns the notes of the melody, the same ones that play as the guide, with
// the syllable of each.
func ExtractReferenceNotes(s *model.Karaoke) []ReferenceNote {
	notes := make([]ReferenceNote, len(s.Melody))
	for i, n := range s.Melody {
		notes[i] = ReferenceNote{StartMS: n.StartMS, DurationMS: n.DurationMS, Pitch: synth.NoteName(n.Key), FreqHz: synth.NoteToFrequency(n.Key)}
		if n.Syllable >= 0 {
			notes[i].Lyric = s.Lyrics[n.Syllable].Text
		}
	}
	return notes
}
