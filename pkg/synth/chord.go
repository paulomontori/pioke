package synth

import (
	"math"
	"strconv"
	"strings"
)

// NoteToFrequency converts a MIDI note (e.g. 60 = C4, 69 = A4) to a frequency in Hz
func NoteToFrequency(midiNote int) float64 {
	return 440.0 * math.Pow(2.0, float64(midiNote-69)/12.0)
}

// FrequencyToNote returns the MIDI number of the note closest to freq.
func FrequencyToNote(freq float64) int {
	return int(math.Round(69 + 12*math.Log2(freq/440)))
}

var noteNames = []string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}

// NoteName returns the name of a MIDI note with its octave (e.g. 61 = "C#4"), in the format
// accepted by NoteNameToFrequency.
func NoteName(midi int) string {
	octave := int(math.Floor(float64(midi)/12)) - 1
	return noteNames[((midi%12)+12)%12] + strconv.Itoa(octave)
}

// AccompanimentNotes spreads a chord to accompany a melody: a bass note and the chord in the middle
// range, below where people usually sing.
func AccompanimentNotes(chord string) (bass int, upper []int, ok bool) {
	freqs := GetChordFrequencies(chord)
	if len(freqs) == 0 {
		return 0, nil, false
	}
	const lowestBass, lowestUpper = 40, 52 // E2 and E3, the range of the guitar
	seen := map[int]bool{}
	for i, f := range freqs {
		class := FrequencyToNote(f) % 12
		if i == 0 {
			bass = lowestBass + ((class-lowestBass)%12+12)%12
		}
		if note := lowestUpper + ((class-lowestUpper)%12+12)%12; !seen[note] {
			seen[note] = true
			upper = append(upper, note)
		}
	}
	return bass, upper, true
}

// letterNotes maps the note letter, without accidentals, to its MIDI number in octave 4 (C4 = 60)
var letterNotes = map[byte]int{'C': 60, 'D': 62, 'E': 64, 'F': 65, 'G': 67, 'A': 69, 'B': 71}

// GetChordFrequencies takes a chord symbol (e.g. "C", "Am", "G7", "E5+", "C7M", "D7/F#") and
// returns the frequencies of its notes in Hz, or nil if the root is not recognized.
func GetChordFrequencies(chord string) []float64 {
	chord = strings.TrimSpace(chord)
	if chord == "" {
		return nil
	}

	// Predefined chords for the key of C major, with specific notes and octaves
	switch chord {
	case "C":
		// C4 (261.63 Hz), E4 (329.63 Hz), G4 (392.00 Hz)
		return []float64{261.63, 329.63, 392.00}
	case "G7":
		// G3 (196.00 Hz), B3 (246.94 Hz), D4 (293.66 Hz), F4 (349.23 Hz)
		return []float64{196.00, 246.94, 293.66, 349.23}
	case "F":
		// F3 (174.61 Hz), A3 (220.00 Hz), C4 (261.63 Hz)
		return []float64{174.61, 220.00, 261.63}
	case "C7":
		// C4 (261.63 Hz), E4 (329.63 Hz), G4 (392.00 Hz), Bb4 (466.16 Hz)
		return []float64{261.63, 329.63, 392.00, 466.16}
	}

	root, quality, ok := splitNoteName(chord)
	if !ok {
		return nil
	}

	// Inverted bass ("D7/F#"): only when what comes after the slash is a note. In "C6/9" the slash
	// separates extensions and is part of the chord quality.
	bass, hasBass := 0, false
	if i := strings.LastIndexByte(quality, '/'); i >= 0 {
		if b, rest, ok := splitNoteName(quality[i+1:]); ok && rest == "" {
			bass, hasBass = b, true
			quality = quality[:i]
		}
	}

	intervals, ok := chordIntervals(quality)
	if !ok {
		// Unknown quality: a plain triad is better than silence.
		intervals = []int{0, 4, 7}
		if isMinorQuality(quality) {
			intervals = []int{0, 3, 7}
		}
	}

	freqs := make([]float64, 0, len(intervals)+1)
	if hasBass {
		for bass >= root {
			bass -= 12
		}
		freqs = append(freqs, NoteToFrequency(bass))
	}
	for _, interval := range intervals {
		freqs = append(freqs, NoteToFrequency(root+interval))
	}
	return freqs
}

// splitNoteName separates the note name at the start of s (e.g. "F#" in "F#m7") from the rest, and
// returns its MIDI number in octave 4. It accepts any accidental, including those that fall on a
// white key ("Cb", "E#") and double ones ("F##", "Bbb").
func splitNoteName(s string) (midi int, rest string, ok bool) {
	if s == "" {
		return 0, "", false
	}
	midi, ok = letterNotes[strings.ToUpper(s[:1])[0]]
	if !ok {
		return 0, "", false
	}
	rest = s[1:]
	for rest != "" {
		switch rest[0] {
		case '#':
			midi++
		case 'b':
			midi--
		default:
			return midi, rest, true
		}
		rest = rest[1:]
	}
	return midi, "", true
}

// isMinorQuality tells "m", "min" and "-" from "maj" and "M".
func isMinorQuality(q string) bool {
	return strings.HasPrefix(q, "-") || strings.HasPrefix(q, "m") && !strings.HasPrefix(q, "maj")
}

// chordTokens are the symbols accepted after the root and the minor mark. The search follows the
// order of the list, so longer symbols come before those that are a prefix of them. It includes the
// Brazilian chord notation ("7M", "5+", "4").
var chordTokens = []struct {
	symbol string
	apply  func(c *chordShape)
}{
	{"maj13", func(c *chordShape) { c.seventh = 11; c.add(14, 21) }},
	{"maj9", func(c *chordShape) { c.seventh = 11; c.add(14) }},
	{"maj7", func(c *chordShape) { c.seventh = 11 }},
	{"maj", func(c *chordShape) {}},
	{"M7", func(c *chordShape) { c.seventh = 11 }},
	{"M9", func(c *chordShape) { c.seventh = 11; c.add(14) }},
	{"7M", func(c *chordShape) { c.seventh = 11 }},
	{"7+", func(c *chordShape) { c.seventh = 11 }},
	{"M", func(c *chordShape) {}},
	{"dom7", func(c *chordShape) { c.seventh = 10 }},
	{"dim7", func(c *chordShape) { c.third, c.fifth, c.seventh = 3, 6, 9 }},
	{"dim", func(c *chordShape) { c.third, c.fifth = 3, 6 }},
	{"°7", func(c *chordShape) { c.third, c.fifth, c.seventh = 3, 6, 9 }},
	{"º7", func(c *chordShape) { c.third, c.fifth, c.seventh = 3, 6, 9 }},
	{"°", func(c *chordShape) { c.third, c.fifth, c.seventh = 3, 6, 9 }},
	{"º", func(c *chordShape) { c.third, c.fifth, c.seventh = 3, 6, 9 }},
	{"ø7", func(c *chordShape) { c.third, c.fifth, c.seventh = 3, 6, 10 }},
	{"ø", func(c *chordShape) { c.third, c.fifth, c.seventh = 3, 6, 10 }},
	{"aug", func(c *chordShape) { c.fifth = 8 }},
	{"5+", func(c *chordShape) { c.fifth = 8 }},
	{"#5", func(c *chordShape) { c.fifth = 8 }},
	{"5-", func(c *chordShape) { c.fifth = 6 }},
	{"b5", func(c *chordShape) { c.fifth = 6 }},
	{"sus2", func(c *chordShape) { c.third = 2 }},
	{"sus4", func(c *chordShape) { c.third = 5 }},
	{"sus", func(c *chordShape) { c.third = 5 }},
	{"add9", func(c *chordShape) { c.add(14) }},
	{"add2", func(c *chordShape) { c.add(14) }},
	{"b13", func(c *chordShape) { c.add(20) }},
	{"#11", func(c *chordShape) { c.add(18) }},
	{"b9", func(c *chordShape) { c.add(13) }},
	{"#9", func(c *chordShape) { c.add(15) }},
	{"9+", func(c *chordShape) { c.add(15) }},
	{"13", func(c *chordShape) { c.impliedSeventh(); c.add(21) }},
	{"11", func(c *chordShape) { c.impliedSeventh(); c.add(17) }},
	{"9", func(c *chordShape) { c.impliedSeventh(); c.add(14) }},
	{"7", func(c *chordShape) { c.seventh = 10 }},
	{"6", func(c *chordShape) { c.sixth = true }},
	{"4", func(c *chordShape) { c.third = 5 }},
	{"2", func(c *chordShape) { c.third = 2 }},
	{"+", func(c *chordShape) { c.fifth = 8 }},
	{"(", func(c *chordShape) {}},
	{")", func(c *chordShape) {}},
	{"/", func(c *chordShape) {}},
	{",", func(c *chordShape) {}},
	{" ", func(c *chordShape) {}},
}

// chordShape accumulates the intervals of a chord, in semitones from the root.
type chordShape struct {
	third, fifth, seventh int // seventh == 0: no seventh
	sixth                 bool
	extensions            []int
}

func (c *chordShape) add(intervals ...int) { c.extensions = append(c.extensions, intervals...) }

// impliedSeventh adds the minor seventh implied by "C9", "C11" and "C13", except when there is
// already a seventh or sixth ("C7M(9)", "C6/9").
func (c *chordShape) impliedSeventh() {
	if c.seventh == 0 && !c.sixth {
		c.seventh = 10
	}
}

// chordIntervals converts a chord quality (what comes after the root, e.g. "m7b5") into intervals.
// ok is false if there is any unrecognized symbol.
func chordIntervals(quality string) (intervals []int, ok bool) {
	if quality == "5" { // power chord: no third
		return []int{0, 7}, true
	}

	c := chordShape{third: 4, fifth: 7}
	rest := quality
	if isMinorQuality(rest) {
		c.third = 3
		if strings.HasPrefix(rest, "min") {
			rest = rest[len("min"):]
		} else {
			rest = rest[1:]
		}
	}

scan:
	for rest != "" {
		for _, tok := range chordTokens {
			if strings.HasPrefix(rest, tok.symbol) {
				tok.apply(&c)
				rest = rest[len(tok.symbol):]
				continue scan
			}
		}
		return nil, false
	}

	intervals = []int{0, c.third, c.fifth}
	if c.sixth {
		intervals = append(intervals, 9)
	}
	if c.seventh != 0 {
		intervals = append(intervals, c.seventh)
	}
	return append(intervals, c.extensions...), true
}

// NoteNameToFrequency converts a note name with its octave (e.g. "G4", "C#5", "Bb3") to a frequency
// in Hz, using scientific notation, in which C4 is middle C (MIDI note 60).
func NoteNameToFrequency(note string) (float64, bool) {
	midi, rest, ok := splitNoteName(strings.TrimSpace(note))
	if !ok {
		return 0, false
	}
	octave, err := strconv.Atoi(rest)
	if err != nil {
		return 0, false
	}
	return NoteToFrequency(midi + (octave-4)*12), true
}
