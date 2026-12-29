package scoring

import (
	"math"
	"math/rand"
	"testing"

	"pioke/pkg/model"
	"pioke/pkg/song"
)

// singer simulates a person singing, with the flaws of a real voice.
type singer struct {
	noteError float64 // standard deviation of the error of each note, in cents
	drift     float64 // error that builds up over the song, in cents
	scoop     float64 // how far below the note it starts, in cents
	lateMS    float64 // standard deviation of the entry
	skip      float64 // fraction of the notes it does not sing
	monotone  bool    // sings everything on the same note
	random    bool    // sings any note
}

var (
	singerGreat   = singer{noteError: 12, scoop: 30, lateMS: 15}
	singerGood    = singer{noteError: 30, scoop: 80, lateMS: 35}
	singerAverage = singer{noteError: 70, drift: 30, scoop: 150, lateMS: 70, skip: 0.03}
	singerBad     = singer{noteError: 180, drift: 80, scoop: 200, lateMS: 120, skip: 0.08}
	singerRandom  = singer{random: true, lateMS: 150, skip: 0.1}
	singerFlat    = singer{monotone: true, noteError: 40, lateMS: 100, skip: 0.05}
)

// perform generates the recording of the voice, with RMS volume level while singing, delayed by
// delayMS and with the noise of an ordinary microphone.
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
		freq := n.FreqHz / 2 // a male voice sings an octave below what is written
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
			for h, a := range []float64{0.5, 1, 0.8, 0.5, 0.3, 0.15, 0.1} { // a vowel, with a weaker fundamental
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

// The score ranges of each kind of singer are a decision of the project: those who do badly must
// not leave discouraged, and 100 is for those who sing really well. The microphone volume and the
// sound delay do not count.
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
		{"excellent", singerGreat, [2]float64{96, 100}, [2]float64{95, 100}},
		{"good", singerGood, [2]float64{92, 99}, [2]float64{88, 97}},
		{"average", singerAverage, [2]float64{84, 93}, [2]float64{74, 84}},
		{"bad", singerBad, [2]float64{60, 80}, [2]float64{45, 60}},
		{"any note", singerRandom, [2]float64{43, 60}, [2]float64{38, 55}},
		{"a single note", singerFlat, [2]float64{43, 60}, [2]float64{38, 55}},
	} {
		for _, mic := range []struct {
			name    string
			level   float64
			delayMS int
		}{{"normal", 0.08, 0}, {"low", 0.006, 0}, {"with delay", 0.08, 200}} {
			recording := encodePCM16Mono(tc.singer.perform(s, mic.level, mic.delayMS, 7))
			for preset, want := range map[*ScoringPreset][2]float64{&PresetEasy: tc.easy, &PresetMedium: tc.medium} {
				if got := Score(s, recording, testSampleRate, 0, *preset, nil).FinalScore; got < want[0] || got > want[1] {
					t.Errorf("singer %s, microphone %s, %s: score %.0f, want %.0f to %.0f", tc.name, mic.name, preset.Name, got, want[0], want[1])
				}
			}
		}
	}
}

// Changing the level must change the score of those who do not sing perfectly.
func TestLevelsDiffer(t *testing.T) {
	s, err := song.LoadSong("../../songs/marcha-soldado.musicxml")
	if err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]singer{"average": singerAverage, "bad": singerBad} {
		recording := encodePCM16Mono(p.perform(s, 0.08, 0, 7))
		last := math.Inf(1)
		for _, preset := range []ScoringPreset{PresetEasy, PresetMedium, PresetHard} {
			got := Score(s, recording, testSampleRate, 0, preset, nil).FinalScore
			if last-got < 8 {
				t.Errorf("singer %s, %s: score %.0f, too close to that of the previous level (%.0f)", name, preset.Name, got, last)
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
			t.Errorf("skipping %.0f%% of the notes got %.0f, want up to %.0f", tc.skip*100, got, tc.max)
		}
	}
}

func TestEase(t *testing.T) {
	for _, p := range []ScoringPreset{PresetEasy, PresetMedium, PresetHard} {
		if lo, hi := ease(0, p.PitchFloor, p.Generosity), ease(100, p.PitchFloor, p.Generosity); lo != p.PitchFloor || math.Abs(hi-100) > 1e-9 {
			t.Errorf("%s: from %.1f to %.1f", p.Name, lo, hi)
		}
		last := -1.0
		for raw := 0.0; raw <= 100; raw++ {
			got := ease(raw, p.PitchFloor, p.Generosity)
			if got < last {
				t.Fatalf("%s: the score fell from %.1f to %.1f at %.0f", p.Name, last, got, raw)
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
			t.Errorf("volume %.3f: heard %.1f Hz (%v), want 196", level, f, ok)
		}
		if _, ok := m.Hear(silence, testSampleRate); ok {
			t.Errorf("volume %.3f: heard a voice in the silence", level)
		}
		if _, ok := m.Hear(voice[:100], testSampleRate); ok {
			t.Error("too few samples are not enough")
		}
	}
}
