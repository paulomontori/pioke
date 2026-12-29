package gui

import (
	"math"
	"testing"

	"pioke/pkg/scoring"
)

func testLane() noteLane {
	return newNoteLane([]scoring.ReferenceNote{{StartMS: 0, DurationMS: 500, FreqHz: 440}, {StartMS: 1000, DurationMS: 500, FreqHz: 523.25}})
}

func TestVoiceIsPlacedInTheOctaveOfTheNote(t *testing.T) {
	lane := testLane()
	for _, tc := range []struct {
		ms     int64
		freq   float64
		midi   float64
		inTune bool
	}{
		{100, 440, 69, true},
		{100, 220, 69, true},     // an octave below
		{100, 1760, 69, true},    // two above
		{100, 493.88, 71, false}, // a whole tone above
		{1200, 261.63, 72, true},
		{900, 523.25, 72, true}, // in a rest, the nearest note counts
	} {
		midi, inTune := lane.place(voicePoint{tc.ms, midiOf(tc.freq)}, 0.8)
		if math.Abs(midi-tc.midi) > 0.01 || inTune != tc.inTune {
			t.Errorf("%.0f Hz at %d ms: pitch %.2f, in tune %v; want %.0f, %v", tc.freq, tc.ms, midi, inTune, tc.midi, tc.inTune)
		}
	}
}

func TestLaneStaysOnScreen(t *testing.T) {
	lane := testLane()
	for _, midi := range []float64{0, 69, 72, 127} {
		if y := lane.y(midi); y < notesTop || y > notesBottom {
			t.Errorf("pitch %.0f drawn at %.0f", midi, y)
		}
	}
	if lane.y(72) >= lane.y(69) {
		t.Error("the highest note should be higher up")
	}
	if left, right := laneX(8000, 10000), laneX(14000, 10000); left != sidePadding || right != screenWidth-sidePadding {
		t.Errorf("the range goes from %.0f to %.0f", left, right)
	}
}

func TestWaves(t *testing.T) {
	lane := newNoteLane([]scoring.ReferenceNote{
		{StartMS: 0, DurationMS: 400, FreqHz: 440}, {StartMS: 400, DurationMS: 400, FreqHz: 523.25},
		{StartMS: 420, DurationMS: 300, FreqHz: 220}, // another voice, at the same time
		{StartMS: 3000, DurationMS: 500, FreqHz: 440},
	})
	waves := lane.waves(0, 5000)
	if len(lane.voices) != 2 || len(waves) != 3 {
		t.Fatalf("%d voices and %d waves", len(lane.voices), len(waves))
	}
	w := waves[0]
	for ms, want := range map[int64]float64{0: 69, 200: 69, 400: 70.5, 600: 72, 800: 72} {
		if midi, _ := w.at(ms); math.Abs(midi-want) > 0.01 {
			t.Errorf("at %d ms the wave is at %.2f, want %.1f", ms, midi, want)
		}
	}
	last, _ := w.at(0)
	for ms := int64(0); ms <= 800; ms += 5 {
		midi, thick := w.at(ms)
		if math.Abs(midi-last) > 0.3 || thick < waveThin || thick > waveThick+0.01 {
			t.Fatalf("jump at %d ms: from %.2f to %.2f, thickness %.1f", ms, last, midi, thick)
		}
		last = midi
	}
}
