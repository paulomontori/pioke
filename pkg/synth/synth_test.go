package synth

import (
	"encoding/binary"
	"math"
	"slices"
	"testing"
	"time"
)

func TestGetChordFrequencies(t *testing.T) {
	freqsC := GetChordFrequencies("C")
	if len(freqsC) != 3 {
		t.Fatalf("Esperado 3 frequências para o acorde C, obtido %d", len(freqsC))
	}

	freqsAm7 := GetChordFrequencies("Am7")
	if len(freqsAm7) != 4 {
		t.Fatalf("Esperado 4 frequências para Am7, obtido %d", len(freqsAm7))
	}
}

func TestEnvelopeADSR(t *testing.T) {
	env := DefaultEnvelope()
	total := 500 * time.Millisecond

	// Início no attack (amplitude crescendo)
	amp0 := env.AmplitudeEnvelope(0, total)
	ampAttack := env.AmplitudeEnvelope(10*time.Millisecond, total)
	if ampAttack <= amp0 {
		t.Errorf("Esperado crescimento no attack, amp0=%f, ampAttack=%f", amp0, ampAttack)
	}

	// Fora da duração total + release
	ampEnd := env.AmplitudeEnvelope(700*time.Millisecond, total)
	if ampEnd != 0.0 {
		t.Errorf("Esperado amplitude 0.0 após release completo, obtido %f", ampEnd)
	}
}

// semitones converte frequências em semitons relativos a refHz.
func semitones(freqs []float64, refHz float64) []int {
	var out []int
	for _, f := range freqs {
		out = append(out, int(math.Round(12*math.Log2(f/refHz))))
	}
	return out
}

func TestChordQualities(t *testing.T) {
	tests := map[string][]int{
		"":        {0, 4, 7},
		"m":       {0, 3, 7},
		"7":       {0, 4, 7, 10},
		"m7":      {0, 3, 7, 10},
		"maj7":    {0, 4, 7, 11},
		"7M":      {0, 4, 7, 11},
		"maj9":    {0, 4, 7, 11, 14},
		"9":       {0, 4, 7, 10, 14},
		"add9":    {0, 4, 7, 14},
		"6":       {0, 4, 7, 9},
		"6/9":     {0, 4, 7, 9, 14},
		"5+":      {0, 4, 8},
		"aug":     {0, 4, 8},
		"dim":     {0, 3, 6},
		"dim7":    {0, 3, 6, 9},
		"°":       {0, 3, 6, 9},
		"m7b5":    {0, 3, 6, 10},
		"m7(b5)":  {0, 3, 6, 10},
		"m(maj7)": {0, 3, 7, 11},
		"4":       {0, 5, 7},
		"7sus4":   {0, 5, 7, 10},
		"7(b9)":   {0, 4, 7, 10, 13},
		"5":       {0, 7},
		"mxyz":    {0, 3, 7}, // desconhecida: cai para a tríade
		"xyz":     {0, 4, 7},
	}
	for quality, want := range tests {
		got := semitones(GetChordFrequencies("D"+quality), NoteToFrequency(62))
		if !slices.Equal(got, want) {
			t.Errorf("D%s = %v, esperado %v", quality, got, want)
		}
	}
}

func TestChordWithBass(t *testing.T) {
	// A/B: Si abaixo da tônica, depois a tríade de Lá
	if got := semitones(GetChordFrequencies("A/B"), 440); !slices.Equal(got, []int{-10, 0, 4, 7}) {
		t.Errorf("A/B = %v", got)
	}
	if got := semitones(GetChordFrequencies("D7/F#"), NoteToFrequency(62)); !slices.Equal(got, []int{-8, 0, 4, 7, 10}) {
		t.Errorf("D7/F# = %v", got)
	}
}

func TestNoteNameToFrequency(t *testing.T) {
	// nome -> número MIDI
	tests := map[string]int{
		"C4": 60, "A4": 69, "C#5": 73, "Bb3": 58,
		"Cb4": 59, "B#3": 60, "E#4": 65, "Fb4": 64,
		"F##4": 67, "Bbb3": 57, "C-1": 0,
	}
	for name, midi := range tests {
		got, ok := NoteNameToFrequency(name)
		if !ok || math.Abs(got-NoteToFrequency(midi)) > 1e-9 {
			t.Errorf("%s = %.2fHz (ok=%v), esperado %.2fHz", name, got, ok, NoteToFrequency(midi))
		}
	}
	for _, name := range []string{"", "C", "H4", "4", "C4x"} {
		if _, ok := NoteNameToFrequency(name); ok {
			t.Errorf("%q deveria ser inválida", name)
		}
	}
	if got := semitones(GetChordFrequencies("Cb"), NoteToFrequency(59)); !slices.Equal(got, []int{0, 4, 7}) {
		t.Errorf("acorde Cb = %v", got)
	}
}

func TestMixTracksReducesVolumeInsteadOfClipping(t *testing.T) {
	pcm := func(samples ...int16) []byte {
		var out []byte
		for _, v := range samples {
			out = binary.LittleEndian.AppendUint16(out, uint16(v))
		}
		return out
	}
	if got := mixTracks([][]byte{pcm(100, -200, 300, 400), pcm(1, 2)}); !slices.Equal(got, pcm(101, -198, 300, 400)) {
		t.Errorf("soma simples = %v", got)
	}
	got := mixTracks([][]byte{pcm(30000, 15000), pcm(30000, 15000)})
	if !slices.Equal(got, pcm(32767, 16383)) {
		t.Errorf("soma que estoura = %v, esperado proporção 2:1 preservada", got)
	}
}
