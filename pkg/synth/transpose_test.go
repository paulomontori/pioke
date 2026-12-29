package synth

import "testing"

func TestTranspose(t *testing.T) {
	for _, tc := range []struct {
		got, want string
	}{
		{TransposeNote("C4", 2), "D4"},
		{TransposeNote("B3", 1), "C4"},
		{TransposeNote("Bb3", -11), "B2"},
		{TransposeNote("", 3), ""},
		{TransposeNote("Eb4", 0), "Eb4"},

		{TransposeKey("C", 3), "Eb"},
		{TransposeKey("Am", 4), "C#m"},
		{TransposeKey("F#", -1), "F"},
		{TransposeKey("Bb", -12), "Bb"},
		{TransposeKey("?", 2), "?"},

		{TransposeChord("Am7", 3, "Eb"), "Cm7"},
		{TransposeChord("G", 3, "Eb"), "Bb"},
		{TransposeChord("D7/F#", 1, "Ab"), "Eb7/G"},
		{TransposeChord("D7/F#", -1, "E"), "C#7/F"},
		{TransposeChord("C6/9", 2, "D"), "D6/9"},
		{TransposeChord("F", 1, "F#"), "F#"},
		{TransposeChord("G", -1, "F#m"), "F#"},
		{TransposeChord("G", 1, "Fm"), "Ab"},
		{TransposeChord("A", 1, ""), "Bb"},
		{TransposeChord("Cmaj7", 2, "D"), "Dmaj7"},
		{TransposeChord("N.C.", 2, "D"), "N.C."},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}

// Going up and down by the same amount must sound the same as the original.
func TestTransposeChordRoundTrip(t *testing.T) {
	for _, chord := range []string{"C7M", "F#m7b5", "Bbsus4", "Ebm/Gb", "G7(13)"} {
		for n := -12; n <= 12; n++ {
			back := TransposeChord(TransposeChord(chord, n, ""), -n, "")
			b1, u1, _ := AccompanimentNotes(chord)
			b2, u2, ok := AccompanimentNotes(back)
			if !ok || b1 != b2 || len(u1) != len(u2) {
				t.Errorf("%s %+d and back = %s", chord, n, back)
			}
		}
	}
}
