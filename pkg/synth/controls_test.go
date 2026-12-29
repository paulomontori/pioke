package synth

import (
	"math"
	"testing"

	"pioke/pkg/model"
)

// sustained is an organ playing the same note for 2 seconds, which does not decay by itself.
func sustained(controls ...model.Control) *model.Karaoke {
	return &model.Karaoke{Title: "T", DurationMS: 2000, Tracks: []model.Track{{Program: 20, Controls: controls,
		Notes: []model.Note{{DurationMS: 2000, Key: 69, Velocity: 100, Syllable: -1}}}}}
}

func renderBacking(t *testing.T, k *model.Karaoke) []byte {
	t.Helper()
	pcm, err := renderRealBytes(k, false)
	if err != nil {
		t.Fatal(err)
	}
	return pcm
}

// channelLevel measures only one side of the stereo: 0 = left, 1 = right.
func channelLevel(pcm []byte, side int) float64 {
	sum := 0.0
	for i := 2 * side; i+1 < len(pcm); i += 4 {
		v := float64(int16(uint16(pcm[i]) | uint16(pcm[i+1])<<8))
		sum += v * v
	}
	return math.Sqrt(sum / float64(len(pcm)/4))
}

func TestVolumeAndExpressionControls(t *testing.T) {
	for name, kind := range map[string]model.ControlKind{"volume": model.Volume, "expression": model.Expression} {
		pcm := renderBacking(t, sustained(model.Control{Kind: kind, Value: 100}, model.Control{StartMS: 1000, Kind: kind, Value: 30}))
		if loud, soft := levelBetween(pcm, 300, 900), levelBetween(pcm, 1300, 1900); soft > loud/3 || soft < loud/40 {
			t.Errorf("%s: level %.0f before and %.0f after turning it down", name, loud, soft)
		}
	}
}

func TestPanControl(t *testing.T) {
	pcm := renderBacking(t, sustained(model.Control{Kind: model.Pan, Value: 0}))
	if l, r := channelLevel(pcm, 0), channelLevel(pcm, 1); r > l/5 {
		t.Errorf("with all the sound on the left: %.0f and %.0f", l, r)
	}
}

func TestSustainPedal(t *testing.T) {
	k := func(controls ...model.Control) *model.Karaoke {
		s := sustained(controls...)
		s.Tracks[0].Notes[0].DurationMS = 300
		// A second note at the end keeps the overall volume the same in both cases.
		s.Tracks[0].Notes = append(s.Tracks[0].Notes, model.Note{StartMS: 1600, DurationMS: 400, Key: 69, Velocity: 100, Syllable: -1})
		return s
	}
	with := levelBetween(renderBacking(t, k(model.Control{Kind: model.Sustain, Value: 127}, model.Control{StartMS: 1200, Kind: model.Sustain})), 700, 1100)
	without := levelBetween(renderBacking(t, k()), 700, 1100)
	if with < 10*without {
		t.Errorf("with pedal %.0f, without pedal %.0f", with, without)
	}
}

func TestPitchBendAndProgramChange(t *testing.T) {
	crossings := func(pcm []byte, fromMS, toMS int) float64 { // approximate frequency of the note
		s := samplesOf(pcm)[SampleRate*fromMS/1000 : SampleRate*toMS/1000]
		n := 0
		for i := 1; i < len(s); i++ {
			if s[i-1] < 0 && s[i] >= 0 {
				n++
			}
		}
		return float64(n) * 1000 / float64(toMS-fromMS)
	}
	flute := sustained(model.Control{Kind: model.BendRange, Value: 12}, model.Control{StartMS: 1000, Kind: model.PitchBend, Value: 8191})
	flute.Tracks[0].Program = 74
	pcm := renderBacking(t, flute)
	if ratio := crossings(pcm, 1300, 1800) / crossings(pcm, 400, 900); ratio < 1.8 || ratio > 2.2 {
		t.Errorf("the note should go up an octave, the frequency changed %.2f times", ratio)
	}

	// Change from organ to guitar halfway: the second note decays.
	k := sustained(model.Control{StartMS: 900, Kind: model.ProgramChange, Value: 25})
	k.Tracks[0].Notes = []model.Note{{DurationMS: 800, Key: 60, Velocity: 100, Syllable: -1}, {StartMS: 1000, DurationMS: 1000, Key: 60, Velocity: 100, Syllable: -1}}
	pcm = renderBacking(t, k)
	organ, guitar := levelBetween(pcm, 600, 750)/levelBetween(pcm, 100, 250), levelBetween(pcm, 1600, 1750)/levelBetween(pcm, 1100, 1250)
	if guitar > organ*0.8 {
		t.Errorf("organ sustain %.2f, guitar sustain %.2f", organ, guitar)
	}
}

// A synthesizer only has 15 channels for instruments. With more tracks, each one keeps its own
// sound.
func TestMoreTracksThanChannels(t *testing.T) {
	k := &model.Karaoke{Title: "T", DurationMS: 20000}
	for i := range 20 {
		k.Tracks = append(k.Tracks, model.Track{Program: 20, Controls: []model.Control{{Kind: model.Volume, Value: 100 - i}},
			Notes: []model.Note{{StartMS: int64(i) * 1000, DurationMS: 600, Key: 60, Velocity: 100, Syllable: -1}}})
	}
	k.Tracks[2].Controls[0].Value = 0
	pcm := renderBacking(t, k)
	for i := range 20 {
		if level := levelBetween(pcm, i*1000+100, i*1000+500); (level < 200) != (i == 2) {
			t.Errorf("track %d with level %.0f", i, level)
		}
	}
}
