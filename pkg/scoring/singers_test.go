package scoring

import (
	"math"
	"math/rand"
	"testing"

	"pioke/pkg/model"
	"pioke/pkg/song"
)

// singer simula uma pessoa cantando, com os defeitos de uma voz de verdade.
type singer struct {
	noteError float64 // desvio padrão do erro de cada nota, em cents
	drift     float64 // erro que se acumula ao longo da música, em cents
	scoop     float64 // quanto entra abaixo da nota, em cents
	lateMS    float64 // desvio padrão da entrada
	skip      float64 // fração das notas que não canta
	monotone  bool    // canta tudo na mesma nota
	random    bool    // canta qualquer nota
}

var (
	singerGreat   = singer{noteError: 12, scoop: 30, lateMS: 15}
	singerGood    = singer{noteError: 30, scoop: 80, lateMS: 35}
	singerAverage = singer{noteError: 70, drift: 30, scoop: 150, lateMS: 70, skip: 0.03}
	singerBad     = singer{noteError: 180, drift: 80, scoop: 200, lateMS: 120, skip: 0.08}
	singerRandom  = singer{random: true, lateMS: 150, skip: 0.1}
	singerFlat    = singer{monotone: true, noteError: 40, lateMS: 100, skip: 0.05}
)

// perform gera a gravação da voz, com volume RMS level enquanto canta, atrasada em delayMS e com o ruído
// de um microfone comum.
func (p singer) perform(s *model.Karaoke, level float64, delayMS int, seed int64) []float64 {
	rng := rand.New(rand.NewSource(seed))
	notes := ExtractReferenceNotes(s)
	out := make([]float64, (int(notes[len(notes)-1].EndMS())+delayMS+500)*testSampleRate/1000)
	phase, breath := 0.0, 0.0
	wander := 0.0
	for _, n := range notes {
		if rng.Float64() < p.skip {
			continue
		}
		wander += rng.NormFloat64() * p.drift / 4
		wander *= 0.9
		freq := n.FreqHz / 2 // uma voz masculina canta uma oitava abaixo do escrito
		if p.monotone {
			freq = 150
		}
		if p.random {
			freq = 110 * math.Pow(2, rng.Float64()*1.3)
		}
		cents := rng.NormFloat64()*p.noteError + wander
		start := (int(n.StartMS)+delayMS)*testSampleRate/1000 + int(rng.NormFloat64()*p.lateMS*testSampleRate/1000)
		length := int(float64(n.DurationMS)*0.88) * testSampleRate / 1000
		for i := range length {
			at := start + i
			if at < 0 || at >= len(out) {
				continue
			}
			t := float64(i) / testSampleRate
			c := cents - p.scoop*math.Exp(-t/0.05) + 25*math.Sin(2*math.Pi*5.3*t)*min(t/0.4, 1)
			phase += 2 * math.Pi * freq * math.Pow(2, c/1200) / testSampleRate
			env := min(1, t/0.04, float64(length-i)/testSampleRate/0.05)
			v := 0.0
			for h, a := range []float64{0.5, 1, 0.8, 0.5, 0.3, 0.15, 0.1} { // vogal, com a fundamental mais fraca
				v += a * math.Sin(float64(h+1)*phase)
			}
			breath = 0.7*breath + 0.3*rng.NormFloat64()
			out[at] = env * level * (v/1.05 + 0.1*breath)
		}
	}
	for i := range out {
		out[i] += 0.0006 * rng.NormFloat64()
	}
	return out
}

// As faixas de nota de cada tipo de cantor são uma decisão do projeto: quem vai mal não pode sair
// desanimado, e 100 é para quem canta bem mesmo. O volume do microfone e o atraso do som não contam.
func TestSingersGetFairScores(t *testing.T) {
	s, err := song.LoadSong("../../songs/marcha-soldado.musicxml")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name         string
		singer       singer
		easy, medium [2]float64
	}{
		{"excelente", singerGreat, [2]float64{96, 100}, [2]float64{95, 100}},
		{"bom", singerGood, [2]float64{92, 99}, [2]float64{88, 97}},
		{"médio", singerAverage, [2]float64{84, 93}, [2]float64{74, 84}},
		{"ruim", singerBad, [2]float64{60, 80}, [2]float64{45, 60}},
		{"qualquer nota", singerRandom, [2]float64{43, 60}, [2]float64{38, 55}},
		{"uma nota só", singerFlat, [2]float64{43, 60}, [2]float64{38, 55}},
	} {
		for _, mic := range []struct {
			name    string
			level   float64
			delayMS int
		}{{"normal", 0.08, 0}, {"baixo", 0.006, 0}, {"com atraso", 0.08, 200}} {
			recording := encodePCM16Mono(tc.singer.perform(s, mic.level, mic.delayMS, 7))
			for preset, want := range map[*ScoringPreset][2]float64{&PresetEasy: tc.easy, &PresetMedium: tc.medium} {
				if got := Score(s, recording, testSampleRate, 0, *preset, nil).FinalScore; got < want[0] || got > want[1] {
					t.Errorf("cantor %s, microfone %s, %s: nota %.0f, esperado de %.0f a %.0f", tc.name, mic.name, preset.Name, got, want[0], want[1])
				}
			}
		}
	}
}

// Trocar de nível precisa mudar a nota de quem não canta perfeitamente.
func TestLevelsDiffer(t *testing.T) {
	s, err := song.LoadSong("../../songs/marcha-soldado.musicxml")
	if err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]singer{"médio": singerAverage, "ruim": singerBad} {
		recording := encodePCM16Mono(p.perform(s, 0.08, 0, 7))
		last := math.Inf(1)
		for _, preset := range []ScoringPreset{PresetEasy, PresetMedium, PresetHard} {
			got := Score(s, recording, testSampleRate, 0, preset, nil).FinalScore
			if last-got < 8 {
				t.Errorf("cantor %s, %s: nota %.0f, perto demais da do nível anterior (%.0f)", name, preset.Name, got, last)
			}
			last = got
		}
	}
}

func TestNotSingingStillScoresLow(t *testing.T) {
	s, err := song.LoadSong("../../songs/marcha-soldado.musicxml")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		skip, max float64
	}{{1, 0}, {0.8, 35}} {
		p := singerGood
		p.skip = tc.skip
		if got := Score(s, encodePCM16Mono(p.perform(s, 0.08, 0, 3)), testSampleRate, 0, PresetEasy, nil).FinalScore; got > tc.max {
			t.Errorf("quem pula %.0f%% das notas tirou %.0f, esperado até %.0f", tc.skip*100, got, tc.max)
		}
	}
}

func TestEase(t *testing.T) {
	for _, p := range []ScoringPreset{PresetEasy, PresetMedium, PresetHard} {
		if lo, hi := ease(0, p.PitchFloor, p.Generosity), ease(100, p.PitchFloor, p.Generosity); lo != p.PitchFloor || math.Abs(hi-100) > 1e-9 {
			t.Errorf("%s: de %.1f a %.1f", p.Name, lo, hi)
		}
		last := -1.0
		for raw := 0.0; raw <= 100; raw++ {
			got := ease(raw, p.PitchFloor, p.Generosity)
			if got < last {
				t.Fatalf("%s: a pontuação caiu de %.1f para %.1f em %.0f", p.Name, last, got, raw)
			}
			last = got
		}
	}
}

func TestVoiceMeter(t *testing.T) {
	for _, level := range []float64{0.08, 0.006} {
		var m VoiceMeter
		noise := rand.New(rand.NewSource(1))
		voice := make([]float64, m.WindowSamples(testSampleRate))
		silence := make([]float64, len(voice))
		for i := range voice {
			silence[i] = 0.0006 * noise.NormFloat64()
			voice[i] = level*math.Sqrt2*math.Sin(2*math.Pi*196*float64(i)/testSampleRate) + silence[i]
		}
		if f, ok := m.Hear(voice, testSampleRate); !ok || math.Abs(1200*math.Log2(f/196)) > 15 {
			t.Errorf("volume %.3f: ouviu %.1f Hz (%v), esperado 196", level, f, ok)
		}
		if _, ok := m.Hear(silence, testSampleRate); ok {
			t.Errorf("volume %.3f: ouviu voz no silêncio", level)
		}
		if _, ok := m.Hear(voice[:100], testSampleRate); ok {
			t.Error("poucas amostras não bastam")
		}
	}
}
