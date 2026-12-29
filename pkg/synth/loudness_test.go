package synth

import (
	"math"
	"testing"

	"pioke/pkg/model"
)

// A loud, isolated hit must not make the rest of the song quiet.
func TestVolumeIgnoresIsolatedPeak(t *testing.T) {
	song := func(withHit bool) *model.Karaoke {
		k := &model.Karaoke{Title: "T", DurationMS: 30000}
		steady := model.Track{Program: 25}
		for i := range int64(60) {
			steady.Notes = append(steady.Notes, model.Note{StartMS: i * 500, DurationMS: 450, Key: 50 + int(i%12), Velocity: 70, Syllable: -1})
		}
		k.Tracks = []model.Track{steady}
		if withHit {
			hit := model.Track{Program: 49}
			for i := range 8 {
				hit.Notes = append(hit.Notes, model.Note{StartMS: 20000, DurationMS: 300, Key: 48 + 3*i, Velocity: 127, Syllable: -1})
			}
			k.Tracks = append(k.Tracks, hit)
		}
		return k
	}
	// Only the first 15 seconds, before the hit.
	begin := func(k *model.Karaoke) float64 {
		samples := samplesOf(RenderSongMix(k, TimbreReal, 1))[:2*sampleAt(15000)]
		sum := 0.0
		for _, v := range samples {
			sum += float64(v) * float64(v)
		}
		return math.Sqrt(sum / float64(len(samples)))
	}
	without, with := begin(song(false)), begin(song(true))
	if diff := 20 * math.Log10(with/without); diff < -3 {
		t.Errorf("the hit lowered the rest of the song by %.1f dB", -diff)
	}
}

func TestSongGain(t *testing.T) {
	const byPeak = realPeak * peakEstimateBias
	for _, tc := range []struct {
		name                 string
		peak, loudness, want float64
	}{
		{"silent", 0, 0, 1},
		{"no average volume", 1, 0, byPeak},
		{"follows the average volume", 1, 0.1, targetLoudness / 0.1},
		{"already loud, goes down", 1, 0.4, targetLoudness / 0.4},
		{"wide dynamics, limits the boost", 1, 0.01, byPeak * maxBoost},
	} {
		if got := songGain(tc.peak, tc.loudness); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("%s: %.3f, want %.3f", tc.name, got, tc.want)
		}
	}
}

func TestGatedLoudnessIgnoresSilence(t *testing.T) {
	if got := gatedLoudness([]float64{0.04, 0, 0.04, 0.0001, 0}); math.Abs(got-0.2) > 1e-9 {
		t.Errorf("%.3f, want 0.2", got)
	}
	if got := gatedLoudness([]float64{0, 0}); got != 0 {
		t.Errorf("silence at %.3f", got)
	}
}
