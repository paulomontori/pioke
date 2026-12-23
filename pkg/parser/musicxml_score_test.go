package parser

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"pioke/pkg/model"
	"pioke/pkg/synth"
)

func TestPlayOrder(t *testing.T) {
	// Cada campo descreve um compasso: [ início e ] fim de repetição, 1/2/3 casas, S segno, C coda,
	// t "to coda", F fine, D D.C., d D.S., - nada.
	parse := func(desc string) []jumpMarks {
		var marks []jumpMarks
		for _, f := range strings.Fields(desc) {
			var m jumpMarks
			for _, c := range f {
				switch c {
				case '[':
					m.repeatStart = true
				case ']':
					m.repeatEnd = true
				case '1', '2', '3':
					m.ending = append(m.ending, int(c-'0'))
				case 'S':
					m.segno = true
				case 'C':
					m.coda = true
				case 't':
					m.toCoda = true
				case 'F':
					m.fine = true
				case 'D':
					m.daCapo = true
				case 'd':
					m.dalSegno = true
				case 'x':
					m.repeatTimes = 3
				}
			}
			marks = append(marks, m)
		}
		return marks
	}
	tests := []struct {
		name, marks string
		want        []int
	}{
		{"sem marcas", "- - -", []int{0, 1, 2}},
		{"repetição desde o começo", "- ] -", []int{0, 1, 0, 1, 2}},
		{"repetição de trecho", "- [ ] -", []int{0, 1, 2, 1, 2, 3}},
		{"três vezes", "[ ]x -", []int{0, 1, 0, 1, 0, 1, 2}},
		{"casas de 1ª e 2ª vez", "[ 1] 2 -", []int{0, 1, 0, 2, 3}},
		{"casa de dois compassos", "[ 1 1] 2 -", []int{0, 1, 2, 0, 3, 4}},
		{"casas 1-2 e 3", "[ 12] 3", []int{0, 1, 0, 1, 0, 2}},
		{"última casa com barra de repetição", "[ 1] 2] -", []int{0, 1, 0, 2, 3}},
		{"dois trechos com casas", "[ 1] 2 [ 1] 2", []int{0, 1, 0, 2, 3, 4, 3, 5}},
		{"D.C. al Fine", "- F - D", []int{0, 1, 2, 3, 0, 1}},
		{"D.C. não refaz repetições", "[ 1] 2F D", []int{0, 1, 0, 2, 3, 0, 2}},
		{"D.S. al Coda", "- S t d C -", []int{0, 1, 2, 3, 1, 2, 4, 5}},
		// Refrão com três finais, Fine no refrão e uma estrofe por passagem (como em "Je te veux").
		{"casas em dois grupos com Fine", "[ 1 2 3 F 1] 2]", []int{0, 1, 4, 5, 0, 2, 4, 6, 0, 3, 4}},
		{"Fine antes da última casa", "[ F 1] 2 -", []int{0, 1, 2, 0, 1, 3, 4}},
		{"repetição depois da Coda", "S t d C[ ] -", []int{0, 1, 2, 0, 1, 3, 4, 3, 4, 5}},
	}
	for _, tt := range tests {
		if got := playOrder(parse(tt.marks)); !slices.Equal(got, tt.want) {
			t.Errorf("%s: %v, esperado %v", tt.name, got, tt.want)
		}
	}
}

func TestParseEndingNumbers(t *testing.T) {
	for in, want := range map[string][]int{"1": {1}, "1, 2": {1, 2}, "1,3": {1, 3}, "2-4": {2, 3, 4}, "": {1}, "x": {1}} {
		if got := parseEndingNumbers(in); !slices.Equal(got, want) {
			t.Errorf("%q = %v, esperado %v", in, got, want)
		}
	}
}

// parseScore monta uma partitura com as partes informadas (nome -> compassos) e a carrega.
func parseScore(t *testing.T, parts ...[]string) *model.Karaoke {
	t.Helper()
	var list, body strings.Builder
	for i, p := range parts {
		id := string(rune('A' + i))
		list.WriteString(`<score-part id="` + id + `"><part-name>` + p[0] + `</part-name></score-part>`)
		body.WriteString(`<part id="` + id + `"><measure>` + strings.Join(p[1:], `</measure><measure>`) + `</measure></part>`)
	}
	s, err := parseMusicXMLBytes([]byte(`<score-partwise><part-list>`+list.String()+`</part-list>`+body.String()+`</score-partwise>`), "Do arquivo")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	return s
}

func xmlNote(step, octave, duration, extra string) string {
	return `<note><pitch><step>` + step + `</step><octave>` + octave + `</octave></pitch><duration>` + duration + `</duration>` + extra + `</note>`
}

const (
	fourFour = `<attributes><divisions>1</divisions><time><beats>4</beats><beat-type>4</beat-type></time></attributes>`
	chordTag = `<chord/>`
)

func lyric(number, syllabic, text string) string {
	return `<lyric number="` + number + `"><syllabic>` + syllabic + `</syllabic><text>` + text + `</text></lyric>`
}

func pitches(notes []model.Note) []string {
	var out []string
	for _, n := range notes {
		out = append(out, synth.NoteName(n.Key))
	}
	return out
}

func TestWholeScoreIsPlayed(t *testing.T) {
	s := parseScore(t,
		[]string{"Piano", fourFour +
			`<note><pitch><step>C</step><octave>3</octave></pitch><duration>4</duration></note>` +
			`<note>` + chordTag + `<pitch><step>G</step><octave>3</octave></pitch><duration>4</duration></note>`},
		[]string{"Flauta", `<attributes><divisions>2</divisions></attributes>` + xmlNote("E", "5", "8", "")},
		[]string{"Canto", `<attributes><divisions>1</divisions></attributes>` + xmlNote("E", "4", "2", lyric("1", "single", "oi")) + xmlNote("F", "4", "2", "")},
	)
	if s.Title != "Do arquivo" {
		t.Errorf("sem título na partitura, esperava o do arquivo, obtido %q", s.Title)
	}
	if s.BPM() != 120 || s.DurationMS != 2000 {
		t.Errorf("sem andamento, esperava 120 BPM: %d, compasso de %dms", s.BPM(), s.DurationMS)
	}
	// A melodia é a voz com letra, mesmo sem ser a primeira parte.
	if got := pitches(s.Melody); !slices.Equal(got, []string{"E4", "F4"}) {
		t.Errorf("melodia = %v", got)
	}
	acc := pitches(accompaniment(s))
	slices.Sort(acc)
	if !slices.Equal(acc, []string{"C3", "E5", "G3"}) {
		t.Errorf("acompanhamento = %v", acc)
	}
}

func TestTransposingInstrument(t *testing.T) {
	s := parseScore(t, []string{"Violão", `<attributes><divisions>1</divisions><transpose><chromatic>-2</chromatic><octave-change>-1</octave-change></transpose></attributes>` + xmlNote("D", "5", "4", "")})
	if got := synth.NoteName(s.Melody[0].Key); got != "C4" {
		t.Errorf("Ré5 escrito, transposto uma oitava e um tom abaixo = %s, esperado C4", got)
	}
}

func TestVersesFollowRepeats(t *testing.T) {
	s := parseScore(t, []string{"Voz",
		fourFour + xmlNote("C", "4", "2", lyric("1", "begin", "u")+lyric("2", "single", "dois")) +
			xmlNote("D", "4", "2", lyric("1", "end", "ma")+lyric("2", "single", "três")) +
			`<barline><repeat direction="backward"/></barline>`,
	})
	expect(t, "letra", s.Lyrics, []model.Syllable{
		{Text: "u", DurationMS: 1000}, {Text: "ma ", StartMS: 1000, DurationMS: 1000}, // o espaço separa as estrofes
		{Text: "dois ", StartMS: 2000, DurationMS: 1000}, {Text: "três", StartMS: 3000, DurationMS: 1000},
	})
}

func TestElidedSyllables(t *testing.T) {
	for want, l := range map[string]mxLyric{
		"que é": {Texts: []string{"que \u035C é"}},
		"de o":  {Texts: []string{"de", "o"}},
	} {
		if got := l.text(); got != want {
			t.Errorf("%q, esperado %q", got, want)
		}
	}
}

func TestTempoFromMetronomeAndMidMeasureChange(t *testing.T) {
	s := parseScore(t, []string{"Voz",
		`<attributes><divisions>1</divisions></attributes>` +
			`<direction><direction-type><metronome><beat-unit>half</beat-unit><per-minute>60</per-minute></metronome></direction-type></direction>` +
			xmlNote("C", "4", "2", "") + `<direction><sound tempo="60"/></direction>` + xmlNote("D", "4", "2", ""),
		xmlNote("E", "4", "4", ""),
	})
	expect(t, "andamentos", s.Tempos, []model.Tempo{{BPM: 120}, {StartMS: 1000, BPM: 60}})
	// 2 tempos a 120 (1s) + 2 tempos a 60 (2s); o compasso seguinte continua a 60.
	if got := melodyLine(s); got != "C4 0-1000, D4 1000-3000, E4 3000-7000" {
		t.Errorf("melodia: %s", got)
	}
}

func TestChordChangesInsideMeasure(t *testing.T) {
	chord := func(step, kind string) string {
		return `<harmony><root><root-step>` + step + `</root-step></root><kind>` + kind + `</kind></harmony>`
	}
	half := xmlNote("C", "4", "2", "")
	s := parseScore(t, []string{"Voz", fourFour + chord("C", "major") + half + chord("G", "dominant") + half, chord("G", "dominant") + half + chord("C", "none") + half, half + half})
	expect(t, "cifras", s.Chords, []model.Chord{{DurationMS: 1000, Name: "C"}, {StartMS: 1000, DurationMS: 2000, Name: "G7"}})
}

func TestLongTieIsOneNoteAndSyllable(t *testing.T) {
	const start, stop = `<tie type="start"/>`, `<tie type="stop"/>`
	s := parseScore(t, []string{"Voz", fourFour + xmlNote("C", "4", "4", start+lyric("1", "single", "la")), xmlNote("C", "4", "4", stop+start), xmlNote("C", "4", "4", stop)},
		[]string{"Piano", xmlNote("E", "3", "4", start), xmlNote("E", "3", "4", stop), xmlNote("E", "3", "4", "")})
	expect(t, "letra", s.Lyrics, []model.Syllable{{Text: "la", DurationMS: 6000}})
	if m, a := melodyLine(s), describeNotes(accompaniment(s)); m != "C4 0-6000" || a != "E3 0-4000, E3 4000-6000" {
		t.Errorf("melodia %s; acompanhamento %s", m, a)
	}
}

func TestChordSymbolsBecomeAccompaniment(t *testing.T) {
	const c = `<harmony><root><root-step>C</root-step></root><kind>major</kind></harmony>`
	s := parseScore(t, []string{"Voz",
		fourFour + c + xmlNote("G", "4", "1", ""), // anacruse: a melodia entra sozinha
		xmlNote("C", "5", "4", ""),
	})
	var bass, upper int
	for _, n := range accompaniment(s) {
		switch at := n.StartMS - 500; {
		case at < 0:
			t.Error("a anacruse ganhou acompanhamento")
		case n.Key == 48 && (at == 0 || at == 1000) && n.DurationMS == 500:
			bass++
		default:
			upper++
		}
	}
	if bass != 2 || upper != 6 {
		t.Errorf("esperava baixo nos tempos 1 e 3 e tríade nos tempos 2 e 4: %+v", s.Tracks)
	}

	// Com outro instrumento na partitura, vale o que está escrito.
	s = parseScore(t, []string{"Voz", fourFour + c + xmlNote("C", "5", "4", "")}, []string{"Baixo", xmlNote("C", "2", "4", "")})
	if got := pitches(accompaniment(s)); !slices.Equal(got, []string{"C2"}) {
		t.Errorf("acompanhamento = %v", got)
	}
}

func TestTitleAndArtistChoice(t *testing.T) {
	const note = `<part id="A"><measure><note><pitch><step>C</step><octave>4</octave></pitch><duration>1</duration></note></measure></part>`
	s, err := parseMusicXMLBytes([]byte(`<score-partwise><work><work-title>Op.52</work-title></work><movement-title>Ave Maria</movement-title>`+
		`<identification><creator type="arranger">Transcrito por Fulano</creator><creator type="composer">Franz Schubert</creator></identification>`+note+`</score-partwise>`), "")
	if err != nil {
		t.Fatal(err)
	}
	if s.Title != "Ave Maria" || s.Artist != "Franz Schubert" {
		t.Errorf("título %q, artista %q", s.Title, s.Artist)
	}
}

func TestHarmonyWithBassAndNoChord(t *testing.T) {
	h := mxHarmony{Root: mxRoot{RootStep: "D"}, Kind: mxKind{Value: "dominant"}, Bass: &mxBass{Step: "F", Alter: 1}}
	if got := harmonyToChordString(h); got != "D7/F#" {
		t.Errorf("cifra com baixo = %q", got)
	}
	if got := harmonyToChordString(mxHarmony{Root: mxRoot{RootStep: "C"}, Kind: mxKind{Value: "none"}}); got != "" {
		t.Errorf("sem acorde = %q", got)
	}
}

func TestOtherEncodings(t *testing.T) {
	const body = `<score-partwise><work><work-title>Canção</work-title></work><part id="A"><measure>` +
		`<note><pitch><step>C</step><octave>4</octave></pitch><duration>1</duration></note></measure></part></score-partwise>`

	utf16le := []byte{0xFF, 0xFE}
	for _, u := range utf16.Encode([]rune(`<?xml version="1.0" encoding="UTF-16"?>` + body)) {
		utf16le = binary.LittleEndian.AppendUint16(utf16le, u)
	}
	latin1 := []byte(`<?xml version="1.0" encoding="ISO-8859-1"?>`)
	for _, r := range body {
		latin1 = append(latin1, byte(r))
	}
	for name, data := range map[string][]byte{"UTF-16": utf16le, "ISO-8859-1": latin1} {
		s, err := parseMusicXMLBytes(data, "")
		if err != nil || s.Title != "Canção" {
			t.Errorf("%s: título %v, erro %v", name, s, err)
		}
	}
}
