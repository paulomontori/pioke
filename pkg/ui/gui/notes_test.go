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
		{100, 220, 69, true},     // uma oitava abaixo
		{100, 1760, 69, true},    // duas acima
		{100, 493.88, 71, false}, // um tom acima
		{1200, 261.63, 72, true},
		{900, 523.25, 72, true}, // na pausa, vale a nota mais próxima
	} {
		midi, inTune := lane.place(voicePoint{tc.ms, midiOf(tc.freq)}, 0.8)
		if math.Abs(midi-tc.midi) > 0.01 || inTune != tc.inTune {
			t.Errorf("%.0f Hz em %d ms: altura %.2f, afinada %v; esperado %.0f, %v", tc.freq, tc.ms, midi, inTune, tc.midi, tc.inTune)
		}
	}
}

func TestLaneStaysOnScreen(t *testing.T) {
	lane := testLane()
	for _, midi := range []float64{0, 69, 72, 127} {
		if y := lane.y(midi); y < notesTop || y > notesBottom {
			t.Errorf("altura %.0f desenhada em %.0f", midi, y)
		}
	}
	if lane.y(72) >= lane.y(69) {
		t.Error("a nota mais aguda deveria ficar mais alta")
	}
	if left, right := laneX(8000, 10000), laneX(14000, 10000); left != sidePadding || right != screenWidth-sidePadding {
		t.Errorf("a faixa vai de %.0f a %.0f", left, right)
	}
}

func TestWaves(t *testing.T) {
	lane := newNoteLane([]scoring.ReferenceNote{
		{StartMS: 0, DurationMS: 400, FreqHz: 440}, {StartMS: 400, DurationMS: 400, FreqHz: 523.25},
		{StartMS: 420, DurationMS: 300, FreqHz: 220}, // outra voz, ao mesmo tempo
		{StartMS: 3000, DurationMS: 500, FreqHz: 440},
	})
	waves := lane.waves(0, 5000)
	if len(lane.voices) != 2 || len(waves) != 3 {
		t.Fatalf("%d vozes e %d ondas", len(lane.voices), len(waves))
	}
	w := waves[0]
	for ms, want := range map[int64]float64{0: 69, 200: 69, 400: 70.5, 600: 72, 800: 72} {
		if midi, _ := w.at(ms); math.Abs(midi-want) > 0.01 {
			t.Errorf("em %d ms a onda está em %.2f, esperado %.1f", ms, midi, want)
		}
	}
	last, _ := w.at(0)
	for ms := int64(0); ms <= 800; ms += 5 {
		midi, thick := w.at(ms)
		if math.Abs(midi-last) > 0.3 || thick < waveThin || thick > waveThick+0.01 {
			t.Fatalf("salto em %d ms: de %.2f para %.2f, espessura %.1f", ms, last, midi, thick)
		}
		last = midi
	}
}
