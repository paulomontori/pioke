package synth

import (
	"math"
	"testing"

	"pioke/pkg/model"
)

// sound é uma nota do acompanhamento de uma música de teste.
type sound struct {
	OffsetMS, DurationMS    int64
	Pitch                   string
	Program, Velocity, Drum int
}

// accompanied monta uma música de 2 segundos só com acompanhamento.
func accompanied(sounds ...sound) *model.Karaoke {
	k := &model.Karaoke{Title: "T", DurationMS: 2000}
	for _, s := range sounds {
		n := model.Note{StartMS: s.OffsetMS, DurationMS: s.DurationMS, Key: s.Drum, Velocity: s.Velocity, Syllable: -1}
		if s.Drum == 0 {
			n.Key = keyOf(s.Pitch)
		}
		k.Tracks = append(k.Tracks, model.Track{Program: s.Program, Drums: s.Drum > 0, Notes: []model.Note{n}})
	}
	return k
}

// sung acrescenta uma nota cantada.
func sung(k *model.Karaoke, start, duration int64, pitch string) *model.Karaoke {
	k.Lyrics = append(k.Lyrics, model.Syllable{StartMS: start, DurationMS: duration, Text: "la"})
	k.Melody = append(k.Melody, model.Note{StartMS: start, DurationMS: duration, Key: keyOf(pitch), Velocity: 100, Syllable: len(k.Lyrics) - 1})
	return k
}

func keyOf(pitch string) int {
	f, _ := NoteNameToFrequency(pitch)
	return FrequencyToNote(f)
}

func levelBetween(pcm []byte, fromMS, toMS int) float64 {
	s := samplesOf(pcm)
	sum, n := 0.0, 0
	for i := SampleRate * fromMS / 1000; i < min(SampleRate*toMS/1000, len(s)); i++ {
		sum += float64(s[i]) * float64(s[i])
		n++
	}
	return math.Sqrt(sum / float64(n))
}

func TestRealTimbreFollowsVelocity(t *testing.T) {
	pcm, err := renderRealBytes(accompanied(
		sound{DurationMS: 800, Pitch: "C4", Program: 49, Velocity: 40},
		sound{OffsetMS: 1000, DurationMS: 800, Pitch: "C4", Program: 49, Velocity: 110},
	), false)
	if err != nil {
		t.Fatal(err)
	}
	if soft, loud := levelBetween(pcm, 200, 700), levelBetween(pcm, 1200, 1700); loud < 2*soft {
		t.Errorf("nota forte com nível %.0f, fraca com %.0f", loud, soft)
	}
}

func TestRealTimbrePlaysDrumsAndInstruments(t *testing.T) {
	render := func(syl sound) []byte {
		pcm, err := renderRealBytes(accompanied(syl), false)
		if err != nil {
			t.Fatal(err)
		}
		return pcm
	}
	drum := render(sound{DurationMS: 200, Drum: 38, Velocity: 90})
	if levelBetween(drum, 0, 100) < 500 {
		t.Error("a caixa da bateria não soou")
	}
	flute := render(sound{DurationMS: 1000, Pitch: "A4", Program: 74, Velocity: 90})
	guitar := render(sound{DurationMS: 1000, Pitch: "A4", Program: 25, Velocity: 90})
	// A flauta sustenta a nota; a corda do violão decai.
	hold := func(pcm []byte) float64 { return levelBetween(pcm, 800, 950) / levelBetween(pcm, 100, 250) }
	if hold(flute) < 1.5*hold(guitar) {
		t.Errorf("flauta sustenta %.2f e violão %.2f; deveriam soar diferentes", hold(flute), hold(guitar))
	}
}

func TestRealTimbreWithoutGuideHasNoMelody(t *testing.T) {
	s := sung(accompanied(sound{DurationMS: 300, Pitch: "C3", Program: 25, Velocity: 80}), 1200, 600, "A4")
	with, err := renderRealBytes(s, true)
	if err != nil {
		t.Fatal(err)
	}
	without, err := renderRealBytes(s, false)
	if err != nil {
		t.Fatal(err)
	}
	if a, b := levelBetween(with, 1300, 1700), levelBetween(without, 1300, 1700); a < 500 || b > a/20 {
		t.Errorf("trecho da melodia: %.0f com guia, %.0f sem guia", a, b)
	}
}

func TestRealTimbreIsRepeatable(t *testing.T) {
	s := accompanied(sound{DurationMS: 500, Pitch: "E4", Program: 1, Velocity: 80})
	for _, timbre := range Timbres {
		if string(RenderSongWithTimbre(s, timbre)) != string(RenderSongWithTimbre(s, timbre)) {
			t.Errorf("%s: a mesma música saiu diferente", timbre)
		}
	}
}

func TestEveryDrumPieceSounds(t *testing.T) {
	for key := 27; key <= 87; key++ {
		// A nota aguda no fim serve de referência de volume.
		pcm, err := renderRealBytes(accompanied(
			sound{DurationMS: 300, Drum: key, Velocity: 90},
			sound{OffsetMS: 1000, DurationMS: 300, Pitch: "C5", Program: 1, Velocity: 90},
		), false)
		if err != nil {
			t.Fatal(err)
		}
		if levelBetween(pcm, 0, 200) < 100 {
			t.Errorf("a peça %d não soou", key)
		}
	}
}

func TestGuideVolumeChangesOnlyTheGuide(t *testing.T) {
	s := sung(accompanied(sound{OffsetMS: 1000, DurationMS: 800, Pitch: "C3", Program: 49, Velocity: 80}), 0, 800, "A4")
	for _, timbre := range []Timbre{TimbreReal, TimbreAdditive} {
		balance := func(gain float64) float64 { // guia em relação ao acompanhamento
			pcm := RenderSongMix(s, timbre, gain)
			return levelBetween(pcm, 200, 700) / levelBetween(pcm, 1200, 1700)
		}
		if got := balance(0.35) / balance(1); got < 0.3 || got > 0.4 {
			t.Errorf("%s: a guia em 35%% ficou em %.2f do normal", timbre, got)
		}
	}
}

func TestCountClickIsShortAndLoud(t *testing.T) {
	pcm := CountClick()
	if ms := len(pcm) * 1000 / (SampleRate * ChannelCount * BytesPerSample); ms > 900 {
		t.Errorf("a batida dura %dms e passaria por cima da seguinte", ms)
	}
	if start, rest := levelBetween(pcm, 0, 60), levelBetween(pcm, 300, 500); start < 1500 || rest > start/5 {
		t.Errorf("nível %.0f no começo e %.0f depois: deveria ser uma batida seca", start, rest)
	}
}

func renderRealBytes(s *model.Karaoke, guide bool) ([]byte, error) {
	gain := 0.0
	if guide {
		gain = 1
	}
	st := newStream()
	err := st.renderReal(s, gain)
	return st.pcm, err
}
