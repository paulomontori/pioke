package synth

import (
	"math"
	"testing"

	"pioke/pkg/model"
)

// Um ataque forte e isolado não pode deixar o resto da música baixo.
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
	// Só os 15 primeiros segundos, antes do ataque.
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
		t.Errorf("o ataque abaixou o resto da música em %.1f dB", -diff)
	}
}

func TestSongGain(t *testing.T) {
	const byPeak = realPeak * peakEstimateBias
	for _, tc := range []struct {
		name                 string
		peak, loudness, want float64
	}{
		{"muda", 0, 0, 1},
		{"sem volume médio", 1, 0, byPeak},
		{"segue o volume médio", 1, 0.1, targetLoudness / 0.1},
		{"já alta, abaixa", 1, 0.4, targetLoudness / 0.4},
		{"dinâmica grande, limita o aumento", 1, 0.01, byPeak * maxBoost},
	} {
		if got := songGain(tc.peak, tc.loudness); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("%s: %.3f, esperado %.3f", tc.name, got, tc.want)
		}
	}
}

func TestGatedLoudnessIgnoresSilence(t *testing.T) {
	if got := gatedLoudness([]float64{0.04, 0, 0.04, 0.0001, 0}); math.Abs(got-0.2) > 1e-9 {
		t.Errorf("%.3f, esperado 0.2", got)
	}
	if got := gatedLoudness([]float64{0, 0}); got != 0 {
		t.Errorf("silêncio em %.3f", got)
	}
}
