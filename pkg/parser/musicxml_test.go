package parser

import (
	"archive/zip"
	"cmp"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"pioke/pkg/model"
	"pioke/pkg/synth"
)

const testParabensMusicXML = `<?xml version="1.0" encoding="UTF-8"?>
<score-partwise version="4.0">
  <work>
    <work-title>Parabéns a Você</work-title>
  </work>
  <identification>
    <creator type="lyricist">Domínio Público</creator>
  </identification>
  <part-list>
    <score-part id="P1">
      <part-name>Voice</part-name>
    </score-part>
  </part-list>
  <part id="P1">
    <measure number="1">
      <attributes>
        <divisions>2</divisions>
        <key><fifths>0</fifths></key>
        <time><beats>4</beats><beat-type>4</beat-type></time>
      </attributes>
      <direction>
        <sound tempo="100"/>
      </direction>
      <harmony>
        <root><root-step>C</root-step></root>
        <kind>major</kind>
      </harmony>
      <note>
        <pitch><step>G</step><octave>4</octave></pitch>
        <duration>1</duration>
        <lyric><syllabic>begin</syllabic><text>Pa</text></lyric>
      </note>
      <note>
        <pitch><step>G</step><octave>4</octave></pitch>
        <duration>1</duration>
        <lyric><syllabic>middle</syllabic><text>ra</text></lyric>
      </note>
      <note>
        <pitch><step>A</step><octave>4</octave></pitch>
        <duration>2</duration>
        <lyric><syllabic>end</syllabic><text>béns</text></lyric>
      </note>
      <note>
        <pitch><step>G</step><octave>4</octave></pitch>
        <duration>2</duration>
        <lyric><syllabic>single</syllabic><text>pra</text></lyric>
      </note>
      <note>
        <pitch><step>C</step><octave>5</octave></pitch>
        <duration>2</duration>
        <lyric><syllabic>begin</syllabic><text>vo</text></lyric>
      </note>
    </measure>
    <measure number="2">
      <harmony>
        <root><root-step>G</root-step></root>
        <kind>dominant</kind>
      </harmony>
      <note>
        <pitch><step>B</step><octave>4</octave></pitch>
        <duration>4</duration>
        <tie type="start"/>
        <lyric><syllabic>end</syllabic><text>cê</text></lyric>
      </note>
      <note>
        <pitch><step>B</step><octave>4</octave></pitch>
        <duration>4</duration>
        <tie type="stop"/>
      </note>
    </measure>
  </part>
</score-partwise>
`

func writeTempMusicXML(t *testing.T, content string) string {
	t.Helper()
	tmpFile, err := os.CreateTemp("", "song_test_*.musicxml")
	if err != nil {
		t.Fatalf("error creating a temporary file: %v", err)
	}
	if _, err := tmpFile.WriteString(content); err != nil {
		t.Fatalf("error writing a temporary file: %v", err)
	}
	tmpFile.Close()
	t.Cleanup(func() { os.Remove(tmpFile.Name()) })
	return tmpFile.Name()
}

func TestParseMusicXML(t *testing.T) {
	path := writeTempMusicXML(t, testParabensMusicXML)

	s, err := ParseMusicXML(path)
	if err != nil {
		t.Fatalf("ParseMusicXML failed: %v", err)
	}

	if s.Title != "Parabéns a Você" {
		t.Errorf("want Title 'Parabéns a Você', got %q", s.Title)
	}
	if s.Artist != "Domínio Público" {
		t.Errorf("want Artist 'Domínio Público', got %q", s.Artist)
	}
	if s.BPM() != 100 {
		t.Errorf("want BPM 100, got %d", s.BPM())
	}
	if s.Key != "C" {
		t.Errorf("want Key 'C', got %q", s.Key)
	}
	if s.TimeSig != "4/4" {
		t.Errorf("want TimeSig '4/4', got %q", s.TimeSig)
	}

	if s.DurationMS != 4800 {
		t.Errorf("want duration 4800, got %d", s.DurationMS)
	}
	expect(t, "chords", s.Chords, []model.Chord{{DurationMS: 2400, Name: "C"}, {StartMS: 2400, DurationMS: 2400, Name: "G7"}})
	// "béns" and "pra" bring the separating space in the text because the next syllable starts a
	// new word (<syllabic> "single"/"begin"). "vo" has no space because "cê" is "end": the same
	// word, just split over two measures.
	expect(t, "lyrics", s.Lyrics, []model.Syllable{
		{Text: "Pa", DurationMS: 300}, {Text: "ra", StartMS: 300, DurationMS: 300}, {Text: "béns ", StartMS: 600, DurationMS: 600},
		{Text: "pra ", StartMS: 1200, DurationMS: 600}, {Text: "vo", StartMS: 1800, DurationMS: 600},
		{Text: "cê", StartMS: 2400, DurationMS: 2400}, // the tied note prolongs the syllable instead of creating another
	})
	if got := melodyLine(s); got != "G4 0-300, G4 300-600, A4 600-1200, G4 1200-1800, C5 1800-2400, B4 2400-4800" {
		t.Errorf("melody: %s", got)
	}
}

// describeNotes writes notes as "C4 0-500", in order.
func describeNotes(notes []model.Note) string {
	notes = slices.Clone(notes)
	slices.SortStableFunc(notes, func(a, b model.Note) int { return cmp.Compare(a.StartMS, b.StartMS) })
	out := make([]string, len(notes))
	for i, n := range notes {
		out[i] = fmt.Sprintf("%s %d-%d", synth.NoteName(n.Key), n.StartMS, n.EndMS())
	}
	return strings.Join(out, ", ")
}

func melodyLine(s *model.Karaoke) string { return describeNotes(s.Melody) }

// accompaniment joins the notes of every track.
func accompaniment(s *model.Karaoke) []model.Note {
	var notes []model.Note
	for _, tr := range s.Tracks {
		notes = append(notes, tr.Notes...)
	}
	return notes
}

func TestPitchName(t *testing.T) {
	tests := []struct {
		pitch *mxPitch
		want  string
	}{
		{&mxPitch{Step: "G", Octave: 4}, "G4"},
		{&mxPitch{Step: "C", Alter: 1, Octave: 5}, "C#5"},
		{&mxPitch{Step: "B", Alter: -1, Octave: 3}, "Bb3"},
		{nil, ""},
	}
	for _, tt := range tests {
		if got := pitchName(tt.pitch); got != tt.want {
			t.Errorf("pitchName(%+v) = %q, want %q", tt.pitch, got, tt.want)
		}
	}
}

func TestHarmonyToChordString(t *testing.T) {
	tests := []struct {
		h    mxHarmony
		want string
	}{
		{mxHarmony{Root: mxRoot{RootStep: "C"}, Kind: mxKind{Value: "major"}}, "C"},
		{mxHarmony{Root: mxRoot{RootStep: "A"}, Kind: mxKind{Value: "minor"}}, "Am"},
		{mxHarmony{Root: mxRoot{RootStep: "G"}, Kind: mxKind{Value: "dominant"}}, "G7"},
		{mxHarmony{Root: mxRoot{RootStep: "F", RootAlter: 1}, Kind: mxKind{Value: "major-seventh"}}, "F#maj7"},
		{mxHarmony{Root: mxRoot{RootStep: "B", RootAlter: -1}, Kind: mxKind{Value: "minor-seventh"}}, "Bbm7"},
	}
	for _, tt := range tests {
		if got := harmonyToChordString(tt.h); got != tt.want {
			t.Errorf("harmonyToChordString(%+v) = %q, want %q", tt.h, got, tt.want)
		}
	}
}

func TestFifthsToKeyName(t *testing.T) {
	if got := fifthsToKeyName(0, ""); got != "C" {
		t.Errorf("fifthsToKeyName(0, \"\") = %q, want \"C\"", got)
	}
	if got := fifthsToKeyName(2, ""); got != "D" {
		t.Errorf("fifthsToKeyName(2, \"\") = %q, want \"D\"", got)
	}
	if got := fifthsToKeyName(0, "minor"); got != "Am" {
		t.Errorf("fifthsToKeyName(0, \"minor\") = %q, want \"Am\"", got)
	}
}

// testTwoVoicePianoMusicXML is a piano measure with two simultaneous voices (right hand = voice 1,
// left hand = voice 2, as in Für Elise): voice 1 has two half notes (C5, D5); after a <backup> that
// rewinds the whole measure, voice 2 plays a whole note (C3) by itself. Only voice 1 (the first one
// found in the document) should become the melody.
const testTwoVoicePianoMusicXML = `<?xml version="1.0" encoding="UTF-8"?>
<score-partwise version="4.0">
  <work><work-title>Duas Vozes</work-title></work>
  <part-list><score-part id="P1"><part-name>Piano</part-name></score-part></part-list>
  <part id="P1">
    <measure number="1">
      <attributes>
        <divisions>1</divisions>
        <time><beats>4</beats><beat-type>4</beat-type></time>
      </attributes>
      <direction><sound tempo="60"/></direction>
      <note>
        <pitch><step>C</step><octave>5</octave></pitch>
        <duration>2</duration>
        <voice>1</voice>
      </note>
      <note>
        <pitch><step>D</step><octave>5</octave></pitch>
        <duration>2</duration>
        <voice>1</voice>
      </note>
      <backup><duration>4</duration></backup>
      <note>
        <pitch><step>C</step><octave>3</octave></pitch>
        <duration>4</duration>
        <voice>2</voice>
      </note>
    </measure>
  </part>
</score-partwise>
`

func TestParseMusicXML_SecondVoiceAccompanies(t *testing.T) {
	path := writeTempMusicXML(t, testTwoVoicePianoMusicXML)

	s, err := ParseMusicXML(path)
	if err != nil {
		t.Fatalf("ParseMusicXML failed: %v", err)
	}
	// The melody has only the 2 notes of voice 1 (right hand); the note of voice 2 (left hand,
	// after the <backup>) sounds along, as accompaniment.
	if got := melodyLine(s); got != "C5 0-2000, D5 2000-4000" {
		t.Errorf("melody: %s", got)
	}
	if got := describeNotes(accompaniment(s)); got != "C3 0-4000" || s.DurationMS != 4000 {
		t.Errorf("accompaniment: %s, duration %d", got, s.DurationMS)
	}
}

func writeTempMXL(t *testing.T, entries map[string]string) string {
	t.Helper()
	tmpFile, err := os.CreateTemp("", "song_test_*.mxl")
	if err != nil {
		t.Fatalf("error creating a temporary file: %v", err)
	}
	t.Cleanup(func() { os.Remove(tmpFile.Name()) })

	zw := zip.NewWriter(tmpFile)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("error creating entry %s in the zip: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("error writing entry %s in the zip: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("error closing the zip: %v", err)
	}
	tmpFile.Close()
	return tmpFile.Name()
}

const testContainerXML = `<?xml version="1.0" encoding="UTF-8"?>
<container>
  <rootfiles>
    <rootfile full-path="score.xml"/>
  </rootfiles>
</container>
`

func TestParseMXL_WithContainerManifest(t *testing.T) {
	path := writeTempMXL(t, map[string]string{
		"META-INF/container.xml": testContainerXML,
		"score.xml":              testParabensMusicXML,
	})

	s, err := ParseMXL(path)
	if err != nil {
		t.Fatalf("ParseMXL failed: %v", err)
	}
	if s.Title != "Parabéns a Você" {
		t.Errorf("want Title 'Parabéns a Você', got %q", s.Title)
	}
	if len(s.Melody) != 6 {
		t.Errorf("want 6 notes, got %d", len(s.Melody))
	}
}

func TestParseMXL_WithoutManifestFallsBackToFirstXML(t *testing.T) {
	path := writeTempMXL(t, map[string]string{
		"my_score.xml": testParabensMusicXML,
	})

	s, err := ParseMXL(path)
	if err != nil {
		t.Fatalf("ParseMXL failed: %v", err)
	}
	if s.Title != "Parabéns a Você" {
		t.Errorf("want Title 'Parabéns a Você', got %q", s.Title)
	}
}

func TestParseMXL_NotAZip(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "not_a_zip_*.mxl")
	if err != nil {
		t.Fatalf("error creating a temporary file: %v", err)
	}
	t.Cleanup(func() { os.Remove(tmpFile.Name()) })
	tmpFile.WriteString("this is not a zip")
	tmpFile.Close()

	if _, err := ParseMXL(tmpFile.Name()); err == nil {
		t.Error("want an error when opening an .mxl that is not a valid zip")
	}
}

func TestSelectMelodyPart(t *testing.T) {
	doc := mxScorePartwise{
		PartList: mxPartList{ScoreParts: []mxScorePart{
			{ID: "P1", PartName: "Piano"},
			{ID: "P2", PartName: "Voice"},
		}},
		Parts: []mxPart{{ID: "P1"}, {ID: "P2"}},
	}
	got := selectMelodyPart(doc)
	if got.ID != "P2" {
		t.Errorf("selectMelodyPart should pick the 'Voice' part (P2), got %q", got.ID)
	}
}
