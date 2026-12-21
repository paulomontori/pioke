package scoring

import (
	"math"
	"math/rand"
	"testing"

	"pioke/pkg/model"
	"pioke/pkg/synth"
)

func guideSong() *model.Song {
	var syl []model.Syllable
	for i, p := range []string{"G4", "G4", "A4", "G4", "C5", "B4", "E4", "A3"} {
		syl = append(syl, model.Syllable{Text: "la", OffsetMS: int64(i) * 400, DurationMS: 400, Pitch: p})
	}
	return &model.Song{Timeline: []model.TimelineEvent{{DurationMS: 3200, ChordStr: "C", Syllables: syl}}}
}

// micCapture simula o microfone captando o áudio estéreo da caixa: volume menor, ruído e um eco.
func micCapture(stereo []byte) []float64 {
	in := DecodePCM16Mono(stereo)
	out := make([]float64, len(in)/2)
	rng := rand.New(rand.NewSource(1))
	const echo = testSampleRate * 20 / 1000
	for i := range out {
		out[i] = 0.4*in[2*i] + 0.002*rng.NormFloat64()
		if i >= echo {
			out[i] += 0.12 * in[2*(i-echo)]
		}
	}
	return out
}

// sing simula uma voz afinada: vibrato de 40 cents e um pequeno desvio próprio de cada nota.
func sing(s *model.Song) []float64 {
	rng := rand.New(rand.NewSource(2))
	var out []float64
	phase := 0.0
	for _, n := range ExtractReferenceNotes(s) {
		offset := rng.NormFloat64() * 10
		for i := range int(n.DurationMS) * testSampleRate / 1000 {
			cents := offset + 40*math.Sin(2*math.Pi*5.5*float64(i)/testSampleRate)
			phase += 2 * math.Pi * n.FreqHz * math.Pow(2, cents/1200) / testSampleRate
			out = append(out, 0.3*math.Sin(phase)+0.12*math.Sin(2*phase))
		}
	}
	return out
}

func TestGuideOnlyRecordingIsFlagged(t *testing.T) {
	s := guideSong()
	for _, timbre := range synth.Timbres {
		pcm := encodePCM16Mono(micCapture(synth.RenderSongWithTimbre(s, timbre)))
		if r := Score(s, pcm, testSampleRate, 0, PresetMedium); !r.GuideOnly {
			t.Errorf("%s: gravação só com o guia não foi sinalizada (nota %.0f)", timbre, r.FinalScore)
		}
	}
}

func TestSingingIsNotFlaggedAsGuide(t *testing.T) {
	s := guideSong()
	r := Score(s, encodePCM16Mono(sing(s)), testSampleRate, 0, PresetMedium)
	if r.GuideOnly {
		t.Error("canto afinado foi confundido com o guia")
	}
	if r.FinalScore < 80 {
		t.Errorf("canto afinado tirou %.0f", r.FinalScore)
	}
}

func TestBackingAloneScoresLow(t *testing.T) {
	s := guideSong()
	guide := Score(s, encodePCM16Mono(micCapture(synth.RenderSong(s))), testSampleRate, 0, PresetMedium)
	for _, timbre := range synth.Timbres {
		pcm := synth.RenderBackingWithTimbre(s, timbre)
		if want := 3200 * testSampleRate / 1000 * 4; len(pcm) != want {
			t.Errorf("%s: %d bytes de áudio, esperado %d", timbre, len(pcm), want)
		}
		r := Score(s, encodePCM16Mono(micCapture(pcm)), testSampleRate, 0, PresetMedium)
		t.Logf("%s: só guia %.0f, só acompanhamento %.0f (afinação %.0f)", timbre, guide.FinalScore, r.FinalScore, r.PitchScore)
		if r.PitchScore > 40 {
			t.Errorf("%s: acompanhamento sozinho tirou %.0f de afinação", timbre, r.PitchScore)
		}
	}
}
