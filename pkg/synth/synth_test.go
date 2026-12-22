package synth

import (
	"encoding/binary"
	"math"
	"slices"
	"testing"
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

func samplesOf(pcm []byte) []int {
	out := make([]int, len(pcm)/4)
	for i := range out {
		out[i] = int(int16(binary.LittleEndian.Uint16(pcm[4*i:])))
	}
	return out
}

func TestToPCMReducesVolumeInsteadOfClipping(t *testing.T) {
	if got := samplesOf(toPCM([]float32{0.5, -0.25})); !slices.Equal(got, []int{16383, -8191}) {
		t.Errorf("sem estouro = %v", got)
	}
	if got := samplesOf(toPCM([]float32{2, 1})); !slices.Equal(got, []int{32767, 16383}) {
		t.Errorf("com estouro = %v, esperado proporção 2:1 preservada", got)
	}
}

// Duas notas iguais seguidas precisam ser ouvidas como duas: o volume tem que recuar entre elas.
func TestRepeatedNotesAreRearticulated(t *testing.T) {
	a4 := Segment{Freqs: []float64{440}, DurationMS: 400}
	for name, render := range map[string]func([]Segment) []byte{"aditivo": RenderSequence, "karplus": RenderSequenceKS} {
		pcm := samplesOf(render([]Segment{a4, a4}))
		peak := func(fromMS, toMS int64) int {
			p := 0
			for _, v := range pcm[sampleAt(fromMS):sampleAt(toMS)] {
				p = max(p, v, -v)
			}
			return p
		}
		if between, after := peak(397, 400), peak(420, 450); after < between*2 {
			t.Errorf("%s: a segunda nota não se destaca (entre: %d, depois: %d)", name, between, after)
		}
	}
}

func TestRenderHasNoClicks(t *testing.T) {
	pcm := samplesOf(RenderSequence([]Segment{
		{Freqs: []float64{440}, DurationMS: 300}, {Freqs: []float64{440}, DurationMS: 300},
		{Freqs: []float64{523.25}, DurationMS: 300}, {DurationMS: 100}, {Freqs: []float64{392}, DurationMS: 7},
	}))
	for i := 1; i < len(pcm); i++ {
		if d := pcm[i] - pcm[i-1]; d > 2500 || d < -2500 {
			t.Fatalf("salto de %d na amostra %d", d, i)
		}
	}
}

func TestNoteNameRoundTrip(t *testing.T) {
	for midi := 0; midi < 128; midi++ {
		freq, ok := NoteNameToFrequency(NoteName(midi))
		if !ok || FrequencyToNote(freq) != midi {
			t.Errorf("%d virou %q", midi, NoteName(midi))
		}
	}
}

func TestAccompanimentNotes(t *testing.T) {
	bass, upper, ok := AccompanimentNotes("D7/F#")
	if !ok || bass != 42 || !slices.Contains(upper, 62) || !slices.Contains(upper, 60) {
		t.Errorf("D7/F# = baixo %d, acorde %v", bass, upper)
	}
	if _, _, ok := AccompanimentNotes(""); ok {
		t.Error("cifra vazia não tem acompanhamento")
	}
}
