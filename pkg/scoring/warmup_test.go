package scoring

import (
	"math"
	"testing"

	"pioke/pkg/model"
	"pioke/pkg/parser"
	"pioke/pkg/songfile"
)

// warmupSong tem 5s de introdução e depois 12 notas de 500ms.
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
	offKey := math.Pow(2, 120.0/1200) // 120 cents acima: perde parte dos pontos no medium
	pcm := buildRecording(notes, func(i int) float64 { return notes[i].FreqHz * offKey })
	r := Score(s, pcm, testSampleRate, 0, PresetMedium, nil)

	for i, nb := range r.Notes {
		if want := i < 6; nb.Warmup != want { // 6 notas de 500ms = 3s, contados depois da introdução
			t.Errorf("nota %d: Warmup = %v, esperado %v", i, nb.Warmup, want)
		}
	}
	// Notas 4 e 8 têm o mesmo pitch, vizinhas iguais e o mesmo erro; só a primeira tem desconto.
	early, late := 100-r.Notes[4].PitchScore, 100-r.Notes[8].PitchScore
	if late < 20 || math.Abs(early-0.8*late) > 0.5 {
		t.Errorf("pontos perdidos: %.1f no começo e %.1f depois, esperado 20%% a menos", early, late)
	}
}

func TestWarmupDoesNotRewardSilence(t *testing.T) {
	s := warmupSong()
	pcm := buildRecording(ExtractReferenceNotes(s), func(int) float64 { return -1 })
	if r := Score(s, pcm, testSampleRate, 0, PresetEasy, nil); r.FinalScore != 0 {
		t.Errorf("silêncio tirou %.1f", r.FinalScore)
	}
}

func TestWarmupKeepsPerfectScore(t *testing.T) {
	if got := easeWarmup(100); got != 100 {
		t.Errorf("nota perfeita virou %.1f", got)
	}
	if got := easeWarmup(0); math.Abs(got-20) > 1e-9 {
		t.Errorf("nota zero virou %.1f, esperado 20", got)
	}
}
