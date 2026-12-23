package parser

import (
	"encoding/xml"
	"fmt"
	"slices"
	"testing"

	"pioke/pkg/songfile"
)

// melody é uma parte cantada parada em C4, para que a outra parte seja o acompanhamento.
func melodyPart(measures int) []string {
	part := []string{"Voz"}
	for i := range measures {
		attributes := ""
		if i == 0 {
			attributes = fourFour
		}
		part = append(part, attributes+xmlNote("C", "4", "4", lyric("1", "single", "la")))
	}
	return part
}

func mark(content string) string {
	return `<direction><direction-type>` + content + `</direction-type></direction>`
}

func dynamics(name string) string { return mark(`<dynamics><` + name + `/></dynamics>`) }

func velocities(events ...songfile.TimelineEvent) []int {
	var out []int
	for _, ev := range events {
		for _, a := range ev.Accompaniment {
			out = append(out, a.Velocity)
		}
	}
	return out
}

func TestDynamics(t *testing.T) {
	q := xmlNote("E", "4", "1", "")
	four := q + q + q + q
	accented := xmlNote("E", "4", "1", `<notations><articulations><accent/></articulations></notations>`)
	cresc, stop := mark(`<wedge type="crescendo"/>`), mark(`<wedge type="stop"/>`)

	for name, tc := range map[string]struct {
		measures []string
		want     []int
	}{
		"sem marca":              {[]string{four}, []int{80, 80, 80, 80}},
		"marca vale até a outra": {[]string{dynamics("p") + four, q + q + dynamics("f") + q + q}, []int{53, 53, 53, 53, 53, 53, 96, 96}},
		"acento e sforzando":     {[]string{q + accented + dynamics("sfz") + q + q}, []int{80, 94, 100, 80}},
		"crescendo até a marca":  {[]string{dynamics("p") + cresc + four + stop, dynamics("f") + four}, []int{53, 64, 75, 85, 96, 96, 96, 96}},
		"crescendo sem destino":  {[]string{dynamics("p") + cresc + four + stop, four}, []int{53, 57, 61, 65, 69, 69, 69, 69}},
		"p súbito":               {[]string{dynamics("mf") + cresc + four + stop, dynamics("p") + four}, []int{80, 84, 88, 92, 53, 53, 53, 53}},
	} {
		tc.measures[0] = fourFour + tc.measures[0]
		s := parseScore(t, melodyPart(len(tc.measures)), append([]string{"Piano"}, tc.measures...))
		if got := velocities(s.Timeline...); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, esperado %v", name, got, tc.want)
		}
	}
}

func TestOrnaments(t *testing.T) {
	notation := func(s string) string { return `<notations>` + s + `</notations>` }
	ornament := func(s string) string { return notation(`<ornaments>` + s + `</ornaments>`) }
	grace := `<note><grace/><pitch><step>D</step><octave>5</octave></pitch></note>`

	// A 120 BPM: semínima de 500ms.
	for name, tc := range map[string]struct {
		notes, want string
	}{
		"apojatura":         {grace + xmlNote("C", "5", "4", ""), "D5 0-70, C5 70-2000"},
		"mordente":          {xmlNote("C", "5", "4", ornament("<mordent/>")), "C5 0-83, B4 83-167, C5 167-2000"},
		"mordente superior": {xmlNote("C", "5", "4", ornament("<inverted-mordent/>")), "C5 0-83, D5 83-167, C5 167-2000"},
		"grupeto":           {xmlNote("C", "5", "4", ornament("<turn/>")), "D5 0-83, C5 83-167, B4 167-250, C5 250-2000"},
		"trêmulo":           {xmlNote("C", "5", "1", ornament("<tremolo>2</tremolo>")), "C5 0-125, C5 125-250, C5 250-375, C5 375-500"},
		"trêmulo duplo": {
			xmlNote("C", "5", "1", ornament(`<tremolo type="start">1</tremolo>`)) + xmlNote("E", "5", "1", ornament(`<tremolo type="stop">1</tremolo>`)),
			"C5 0-250, E5 250-500, C5 500-750, E5 750-1000",
		},
		"staccato": {xmlNote("C", "5", "2", notation("<articulations><staccato/></articulations>")), "C5 0-500"},
		"arpejo": {
			xmlNote("C", "5", "4", notation("<arpeggiate/>")) + `<note>` + chordTag + `<pitch><step>E</step><octave>5</octave></pitch><duration>4</duration>` + notation("<arpeggiate/>") + `</note>`,
			"C5 0-2000, E5 35-2000",
		},
	} {
		s := parseScore(t, melodyPart(1), []string{"Piano", fourFour + tc.notes})
		acc := s.Timeline[0].Accompaniment
		slices.SortStableFunc(acc, func(a, b songfile.Syllable) int { return int(a.OffsetMS - b.OffsetMS) })
		got := ""
		for i, a := range acc {
			if i > 0 {
				got += ", "
			}
			got += fmt.Sprintf("%s %d-%d", a.Pitch, a.OffsetMS, a.OffsetMS+a.DurationMS)
		}
		if got != tc.want {
			t.Errorf("%s: %s, esperado %s", name, got, tc.want)
		}
	}

	s := parseScore(t, melodyPart(1), []string{"Piano", fourFour + xmlNote("C", "5", "4", ornament("<trill-mark/>"))})
	if got := pitches(s.Timeline[0].Accompaniment); len(got) != 24 || got[0] != "C5" || got[1] != "D5" {
		t.Errorf("trinado de 2s = %v", got)
	}
}

func TestSungNotesKeepTheirTiming(t *testing.T) {
	trill := `<notations><ornaments><trill-mark/></ornaments><articulations><staccato/></articulations></notations>`
	s := parseScore(t, []string{"Voz", fourFour + xmlNote("C", "4", "4", lyric("1", "single", "la")+trill)})
	if syl := s.Timeline[0].Syllables; len(syl) != 1 || syl[0].DurationMS != 2000 {
		t.Errorf("a melodia cantada não pode mudar com os enfeites: %+v", syl)
	}
}

func TestInstruments(t *testing.T) {
	s, err := parseMusicXMLBytes([]byte(`<score-partwise><part-list>
		<score-part id="V"><part-name>Voz</part-name></score-part>
		<score-part id="F"><part-name>Pífano</part-name><score-instrument id="F1"><instrument-name>Pífano</instrument-name></score-instrument>
			<midi-instrument id="F1"><midi-channel>2</midi-channel><midi-program>73</midi-program></midi-instrument></score-part>
		<score-part id="N"><part-name>Violao</part-name></score-part>
		<score-part id="D"><part-name>Bateria</part-name>
			<score-instrument id="D1"><instrument-name>Bumbo</instrument-name></score-instrument><score-instrument id="D2"><instrument-name>Caixa</instrument-name></score-instrument>
			<midi-instrument id="D1"><midi-channel>10</midi-channel><midi-unpitched>37</midi-unpitched></midi-instrument>
			<midi-instrument id="D2"><midi-channel>10</midi-channel><midi-unpitched>39</midi-unpitched></midi-instrument></score-part>
		<score-part id="P"><part-name>Percussão</part-name></score-part>
		</part-list>
		<part id="V"><measure>`+fourFour+xmlNote("C", "4", "4", lyric("1", "single", "la"))+`</measure></part>
		<part id="F"><measure>`+fourFour+xmlNote("C", "6", "4", "")+`</measure></part>
		<part id="N"><measure>`+fourFour+xmlNote("C", "3", "4", "")+`</measure></part>
		<part id="D"><measure>`+fourFour+
		`<note><unpitched><display-step>F</display-step><display-octave>4</display-octave></unpitched><duration>2</duration><instrument id="D1"/></note>
		<note><unpitched><display-step>C</display-step><display-octave>5</display-octave></unpitched><duration>2</duration><instrument id="D2"/></note></measure></part>
		<part id="P"><measure>`+fourFour+`<note><unpitched><display-step>G</display-step><display-octave>5</display-octave></unpitched><duration>4</duration></note></measure></part>
		</score-partwise>`), "x")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, a := range s.Timeline[0].Accompaniment {
		got = append(got, fmt.Sprintf("%s/%d/%d@%d", a.Pitch, a.Program, a.Drum, a.OffsetMS))
	}
	slices.Sort(got)
	want := []string{"/0/36@0", "/0/38@1000", "/0/42@0", "C3/25/0@0", "C6/73/0@0"}
	if !slices.Equal(got, want) {
		t.Errorf("nota/instrumento/peça = %v, esperado %v", got, want)
	}
}

func TestProgramByName(t *testing.T) {
	for name, want := range map[string]int{
		"Violao": 25, "Violão 2": 25, "Viola": 42, "Violino I": 41, "Violoncelo": 43, "Contrabaixo": 33,
		"Baixo elétrico": 34, "Baixo": 34, "Alto Sax": 66, "Alto": 54, "Harpsichord": 7, "Piano": 1, "": 1,
	} {
		if got := programByName(name); got != want {
			t.Errorf("programByName(%q) = %d, esperado %d", name, got, want)
		}
	}
}

// O MuseScore toca a zabumba com um kit de fanfarra, em que as teclas não são as da bateria comum.
func TestMarchingKitUsesPieceNames(t *testing.T) {
	list := mxPartList{ScoreParts: []mxScorePart{{
		ID: "Z", PartName: "Zabumba",
		Instruments: []mxScoreInstrument{{"Z1", "Bass Drum 1"}, {"Z2", "Bass Drum 2"}, {"Z3", "Bass Drum 5 Rim Knock"}, {"Z4", "Outra"}},
		Midi:        []mxMidiInstrument{{"Z1", 10, 60, 38}, {"Z2", 10, 60, 50}, {"Z3", 10, 60, 88}, {"Z4", 10, 60, 61}},
	}, {
		ID: "B", PartName: "Bateria",
		Instruments: []mxScoreInstrument{{"B1", "Bass Drum 2"}},
		Midi:        []mxMidiInstrument{{"B1", 10, 1, 50}},
	}}}
	drum := func(part, id string) int {
		var n scoreNote
		note := mxNote{Unpitched: &mxUnpitched{}}
		if err := xml.Unmarshal([]byte(`<note><instrument id="`+id+`"/></note>`), &note); err != nil {
			t.Fatal(err)
		}
		newPartSounds(list, part).apply(&n, &note, false)
		return n.drum
	}
	if got := []int{drum("Z", "Z1"), drum("Z", "Z2"), drum("Z", "Z3"), drum("Z", "Z4")}; !slices.Equal(got, []int{36, 41, 37, 60}) {
		t.Errorf("zabumba = %v", got)
	}
	if got := drum("B", "B1"); got != 49 {
		t.Errorf("num kit comum vale a tecla do arquivo: %d", got)
	}
}
