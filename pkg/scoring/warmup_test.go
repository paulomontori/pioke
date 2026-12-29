package scoring

import (
	"math"
	"testing"

	"pioke/pkg/model"
	"pioke/pkg/parser"
	"pioke/pkg/songfile"
)

// warmupSong has a 5s introduction and then 12 notes of 500ms.
func warmupSong() *model.Karaoke {
	var syl []songfile.Syllable
	for i := range 12 {
		syl = append(syl, songfile.Syllable{OffsetMS: int64(i) * 500, DurationMS: 500, Pitch: []string{"A3", "D4"}[i%2]})
	}
	return parser.FromSong(&songfile.Song{Timeline: []songfile.TimelineEvent{{DurationMS: 5000, ChordStr: "C"}, {TimeMS: 5000, DurationMS: 6000, Syllables: syl}}})
}

func TestWarmupReducesPenaltyBy20Percent(t *testing.T) {
	s := warmupSong()
	notes := ExtractReferenceNotes(s)
	offKey := math.Pow(2, 120.0/1200) // 120 cents above: loses part of the points in medium
	pcm := buildRecording(notes, func(i int) float64 { return notes[i].FreqHz * offKey })
	r := Score(s, pcm, testSampleRate, 0, PresetMedium, nil)

	for i, nb := range r.Notes {
		if want := i < 6; nb.Warmup != want { // 6 notes of 500ms = 3s, counted after the introduction
			t.Errorf("note %d: Warmup = %v, want %v", i, nb.Warmup, want)
		}
	}
	// Notes 4 and 8 have the same pitch, the same neighbors and the same error; only the first has
	// the discount.
	early, late := 100-r.Notes[4].PitchScore, 100-r.Notes[8].PitchScore
	if late < 20 || math.Abs(early-0.8*late) > 0.5 {
		t.Errorf("points lost: %.1f at the start and %.1f later, want 20%% less", early, late)
	}
}

func TestWarmupDoesNotRewardSilence(t *testing.T) {
	s := warmupSong()
	pcm := buildRecording(ExtractReferenceNotes(s), func(int) float64 { return -1 })
	if r := Score(s, pcm, testSampleRate, 0, PresetEasy, nil); r.FinalScore != 0 {
		t.Errorf("silence got %.1f", r.FinalScore)
	}
}

func TestWarmupKeepsPerfectScore(t *testing.T) {
	if got := easeWarmup(100); got != 100 {
		t.Errorf("a perfect score became %.1f", got)
	}
	if got := easeWarmup(0); math.Abs(got-20) > 1e-9 {
		t.Errorf("a zero score became %.1f, want 20", got)
	}
}
