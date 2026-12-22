package synth

import (
	"math"
	"strconv"
	"strings"
)

// NoteToFrequency converte nota MIDI (ex: 60 = C4, 69 = A4) em frequência Hz
func NoteToFrequency(midiNote int) float64 {
	return 440.0 * math.Pow(2.0, float64(midiNote-69)/12.0)
}

// FrequencyToNote retorna o número MIDI da nota mais próxima de freq.
func FrequencyToNote(freq float64) int {
	return int(math.Round(69 + 12*math.Log2(freq/440)))
}

var noteNames = []string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}

// NoteName retorna o nome de uma nota MIDI com oitava (ex: 61 = "C#4"), no formato aceito por
// NoteNameToFrequency.
func NoteName(midi int) string {
	octave := int(math.Floor(float64(midi)/12)) - 1
	return noteNames[((midi%12)+12)%12] + strconv.Itoa(octave)
}

// AccompanimentNotes distribui uma cifra para acompanhar uma melodia: uma nota de baixo e o acorde
// na região média, abaixo de onde se costuma cantar.
func AccompanimentNotes(chord string) (bass int, upper []int, ok bool) {
	freqs := GetChordFrequencies(chord)
	if len(freqs) == 0 {
		return 0, nil, false
	}
	const lowestBass, lowestUpper = 40, 52 // E2 e E3, a região do violão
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

// letterNotes mapeia a letra da nota, sem acidente, para seu número MIDI na oitava 4 (C4 = 60)
var letterNotes = map[byte]int{'C': 60, 'D': 62, 'E': 64, 'F': 65, 'G': 67, 'A': 69, 'B': 71}

// GetChordFrequencies recebe uma cifra (ex: "C", "Am", "G7", "E5+", "C7M", "D7/F#") e retorna as
// frequências Hz das notas, ou nil se a tônica não for reconhecida.
func GetChordFrequencies(chord string) []float64 {
	chord = strings.TrimSpace(chord)
	if chord == "" {
		return nil
	}

	// Acordes pré-mapeados para o tom de Dó Maior (C) com notas e oitavas específicas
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

	// Baixo invertido ("D7/F#"): só quando o que vem depois da barra é uma nota. Em "C6/9" a barra
	// separa extensões e faz parte da qualidade do acorde.
	bass, hasBass := 0, false
	if i := strings.LastIndexByte(quality, '/'); i >= 0 {
		if b, rest, ok := splitNoteName(quality[i+1:]); ok && rest == "" {
			bass, hasBass = b, true
			quality = quality[:i]
		}
	}

	intervals, ok := chordIntervals(quality)
	if !ok {
		// Qualidade desconhecida: melhor uma tríade simples que silêncio.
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

// splitNoteName separa o nome de nota no início de s (ex: "F#" em "F#m7") do restante, e retorna
// seu número MIDI na oitava 4. Aceita qualquer acidente, inclusive os que caem em tecla branca
// ("Cb", "E#") e os dobrados ("F##", "Bbb").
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

// isMinorQuality distingue "m", "min" e "-" de "maj" e "M".
func isMinorQuality(q string) bool {
	return strings.HasPrefix(q, "-") || strings.HasPrefix(q, "m") && !strings.HasPrefix(q, "maj")
}

// chordTokens são os símbolos aceitos depois da tônica e da marca de menor. A busca segue a ordem
// da lista, então símbolos mais longos vêm antes dos que são prefixo deles. Inclui a notação
// brasileira de cifras ("7M", "5+", "4").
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

// chordShape acumula os intervalos de um acorde, em semitons a partir da tônica.
type chordShape struct {
	third, fifth, seventh int // seventh == 0: sem sétima
	sixth                 bool
	extensions            []int
}

func (c *chordShape) add(intervals ...int) { c.extensions = append(c.extensions, intervals...) }

// impliedSeventh acrescenta a sétima menor que "C9", "C11" e "C13" subentendem, exceto quando já
// há uma sétima ou sexta ("C7M(9)", "C6/9").
func (c *chordShape) impliedSeventh() {
	if c.seventh == 0 && !c.sixth {
		c.seventh = 10
	}
}

// chordIntervals converte a qualidade de uma cifra (o que vem depois da tônica, ex: "m7b5") em
// intervalos. ok é false se houver algum símbolo não reconhecido.
func chordIntervals(quality string) (intervals []int, ok bool) {
	if quality == "5" { // power chord: sem terça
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

// NoteNameToFrequency converte um nome de nota com oitava (ex: "G4", "C#5", "Bb3") em frequência Hz,
// usando a notação científica onde C4 é o Dó central (nota MIDI 60).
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
