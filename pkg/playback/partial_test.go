package playback

import (
	"encoding/binary"
	"math"
	"testing"

	"pioke/pkg/parser"
	"pioke/pkg/scoring"
	"pioke/pkg/songfile"
	"pioke/pkg/synth"
)

// Someone who sings well and stops halfway must not lose points for what did not get to play.
func TestPartialScoreIgnoresTheRest(t *testing.T) {
	file := &songfile.Song{}
	for i := range 8 {
		file.Timeline = append(file.Timeline, songfile.TimelineEvent{TimeMS: int64(i) * 1000, DurationMS: 1000, Syllables: []songfile.Syllable{
			{Text: "la ", DurationMS: 900, Pitch: []string{"A4", "C5"}[i%2]},
		}})
	}
	s := parser.FromSong(file)
	const stop = 3400 // in the middle of the fourth note
	pcm := make([]byte, 2*synth.SampleRate*stop/1000)
	for i := range len(pcm) / 2 {
		ms := i * 1000 / synth.SampleRate
		freq, _ := synth.NoteNameToFrequency(file.Timeline[ms/1000].Syllables[0].Pitch)
		if ms%1000 < 900 {
			v := 9000 * math.Sin(2*math.Pi*freq*float64(i)/synth.SampleRate)
			binary.LittleEndian.PutUint16(pcm[2*i:], uint16(int16(v)))
		}
	}

	r := Recording{Song: s, PCM: pcm, StoppedAtMS: stop}
	partial := r.Score(scoring.PresetMedium)
	if len(partial.Notes) != 3 || partial.FinalScore < 90 || partial.CoverageScore != 100 {
		t.Errorf("partial score = %.0f with %d notes, coverage %.0f", partial.FinalScore, len(partial.Notes), partial.CoverageScore)
	}
	r.StoppedAtMS = 0
	if whole := r.Score(scoring.PresetMedium); len(whole.Notes) != 8 || whole.FinalScore > partial.FinalScore-30 {
		t.Errorf("as a whole song = %.0f with %d notes", whole.FinalScore, len(whole.Notes))
	}
	if len(s.Melody) != 8 {
		t.Error("the original song was changed")
	}
}

func TestSongsWithoutLyricsAreNotScored(t *testing.T) {
	s := parser.FromSong(&songfile.Song{Title: "Instrumental", Timeline: []songfile.TimelineEvent{{DurationMS: 200, Lyric: "[SOLO]", Syllables: []songfile.Syllable{{DurationMS: 200, Pitch: "C4"}}}}})
	session := Start(s, &fakeRenderer{}, synth.NewStream(nil), Options{})
	<-session.Done()
	session.Stop()
	session.recording = &Recording{Song: s} // no microphone in the test
	if session.HasSinging() || session.Recording() != nil {
		t.Error("a song without lyrics is not scored")
	}
}

func TestSongsWithoutMelodyAreNotScored(t *testing.T) {
	s := parser.FromSong(&songfile.Song{Title: "Lyrics only", Timeline: []songfile.TimelineEvent{{DurationMS: 200, Lyric: "la", ChordStr: "C"}}})
	if Scorable(s) {
		t.Error("without a melody there is nothing to compare the singing with")
	}
}
