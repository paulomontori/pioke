package parser

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf16"

	"pioke/pkg/i18n"
	"pioke/pkg/model"
)

// ParseMusicXML reads a plain text MusicXML file (.musicxml/.xml partwise) and converts it to
// model.Karaoke. For the compressed format (.mxl), use ParseMXL.
//
// What is played:
//   - Every part, staff, voice and chord note of a <score-partwise>, already at the pitch it
//     sounds (<transpose>). The sung melody becomes Melody and Lyrics; everything else becomes
//     Tracks. See melodyVoice for how the melody is chosen.
//   - The measures in playing order: repeats, 1st and 2nd endings, D.C., D.S., Coda and Fine
//     (see playOrder). On each pass the lyrics use the corresponding verse.
//   - The tempo (<sound tempo="…"> or a metronome mark) in force at each point. Without any, it is
//     120, as in notation programs.
//   - If the score only has a melody and chords (<harmony>), a simple accompaniment generated from
//     the chords (see addChordAccompaniment).
//
// Unpitched percussion notes, grace notes, dynamics and articulation are handled in
// musicxml_expression.go.
func ParseMusicXML(filePath string) (*model.Karaoke, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, i18n.Errorf("error reading the MusicXML file: %w", err)
	}
	return parseMusicXMLBytes(data, titleFromPath(filePath))
}

// titleFromPath is the title used when the score does not give one.
func titleFromPath(path string) string {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return collapseWhitespace(strings.NewReplacer("_", " ", "-", " ").Replace(name))
}

// ParseMXL reads a compressed MusicXML file (.mxl, a ZIP with META-INF/container.xml and the
// score-partwise document) and converts it to model.Karaoke, reusing the logic of ParseMusicXML on
// the decompressed XML.
func ParseMXL(filePath string) (*model.Karaoke, error) {
	zr, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, i18n.Errorf("error opening the .mxl file (zip): %w", err)
	}
	defer zr.Close()

	rootName := mxlRootFile(zr.File)
	if rootName == "" {
		return nil, i18n.Errorf(".mxl without any recognizable MusicXML document")
	}

	var root *zip.File
	for _, f := range zr.File {
		if f.Name == rootName {
			root = f
			break
		}
	}
	if root == nil {
		return nil, i18n.Errorf(".mxl: the declared root file (%s) was not found inside the zip", rootName)
	}

	rc, err := root.Open()
	if err != nil {
		return nil, i18n.Errorf("error opening %s inside the .mxl: %w", rootName, err)
	}
	defer rc.Close()

	data, err := io.ReadAll(rc)
	if err != nil {
		return nil, i18n.Errorf("error reading %s inside the .mxl: %w", rootName, err)
	}

	return parseMusicXMLBytes(data, titleFromPath(filePath))
}

// mxlRootFile determines which entry of the .mxl is the main MusicXML document: it reads the
// META-INF/container.xml manifest when present (as defined by the .mxl format), and falls back to
// the first .xml/.musicxml entry outside META-INF/ if the manifest is missing or invalid.
func mxlRootFile(files []*zip.File) string {
	for _, f := range files {
		if f.Name != "META-INF/container.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			break
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			break
		}
		var container mxlContainer
		if err := xml.Unmarshal(data, &container); err == nil {
			for _, rf := range container.RootFiles {
				if rf.FullPath != "" {
					return rf.FullPath
				}
			}
		}
		break
	}

	for _, f := range files {
		if strings.HasPrefix(f.Name, "META-INF/") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(f.Name))
		if ext == ".xml" || ext == ".musicxml" {
			return f.Name
		}
	}
	return ""
}

func parseMusicXMLBytes(data []byte, fallbackTitle string) (*model.Karaoke, error) {
	dec, err := newXMLDecoder(data)
	if err != nil {
		return nil, i18n.Errorf("error decoding the MusicXML: %w", err)
	}
	var doc mxScorePartwise
	if err := dec.Decode(&doc); err != nil {
		return nil, i18n.Errorf("error decoding the MusicXML: %w", err)
	}
	if len(doc.Parts) == 0 {
		return nil, i18n.Errorf("MusicXML without any <part>")
	}

	k := &model.Karaoke{
		// When there are both, <movement-title> is the song and <work-title> the collection (e.g.
		// "Op.52").
		Title:  collapseWhitespace(firstNonEmpty(doc.MovementTitle, doc.Work.WorkTitle, fallbackTitle)),
		Artist: collapseWhitespace(doc.Identification.creatorName()),
	}
	translateScore(k, doc)
	return k, nil
}

// newXMLDecoder prepares the reading of documents in UTF-8, UTF-16 and ISO-8859-1; the last two are
// used by older notation programs, and encoding/xml only understands UTF-8.
func newXMLDecoder(data []byte) (*xml.Decoder, error) {
	utf16Order := binary.ByteOrder(nil)
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		utf16Order = binary.LittleEndian
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		utf16Order = binary.BigEndian
	}
	if utf16Order != nil {
		units := make([]uint16, 0, len(data)/2)
		for i := 2; i+1 < len(data); i += 2 {
			units = append(units, utf16Order.Uint16(data[i:]))
		}
		data = []byte(string(utf16.Decode(units)))
	}

	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.CharsetReader = func(charset string, input io.Reader) (io.Reader, error) {
		switch strings.ToLower(charset) {
		case "utf-16", "utf16": // already converted above
			return input, nil
		case "iso-8859-1", "latin1", "windows-1252", "us-ascii":
			raw, err := io.ReadAll(input)
			if err != nil {
				return nil, err
			}
			runes := make([]rune, len(raw))
			for i, b := range raw {
				runes[i] = rune(b)
			}
			return strings.NewReader(string(runes)), nil
		default:
			return nil, i18n.Errorf("unsupported encoding: %s", charset)
		}
	}
	return dec, nil
}

// selectMelodyPart picks the <part> most likely to have the sung melody: it looks for a suggestive
// name ("voice", "vocal", "melody"/"melodia", "lead") in <part-name>, and falls back to the first
// part of the file if none matches.
var melodyPartNameRe = regexp.MustCompile(`(?i)voc|voice|melod|lead`)

func selectMelodyPart(doc mxScorePartwise) mxPart {
	names := make(map[string]string, len(doc.PartList.ScoreParts))
	for _, sp := range doc.PartList.ScoreParts {
		names[sp.ID] = sp.PartName
	}
	for _, part := range doc.Parts {
		if melodyPartNameRe.MatchString(names[part.ID]) {
			return part
		}
	}
	return doc.Parts[0]
}

func hasTieStop(ties []mxTie) bool {
	for _, t := range ties {
		if t.Type == "stop" {
			return true
		}
	}
	return false
}

// pitchName converts <pitch> (step + alter + octave) to the scientific notation used in
// synth.NoteNameToFrequency (e.g. "G4", "C#5", "Bb3").
func pitchName(p *mxPitch) string {
	if p == nil {
		return ""
	}
	name := p.Step
	// Quarter-tone alterations are rounded to the nearest semitone.
	switch alter := int(math.Round(p.Alter)); {
	case alter > 0:
		name += strings.Repeat("#", alter)
	case alter < 0:
		name += strings.Repeat("b", -alter)
	}
	return fmt.Sprintf("%s%d", name, p.Octave)
}

// mxKindSuffix maps the standard MusicXML <kind> to the short chord suffix recognized by
// synth.GetChordFrequencies. An unknown "kind" falls back to major (no suffix).
var mxKindSuffix = map[string]string{
	"major":               "",
	"minor":               "m",
	"dominant":            "7",
	"minor-seventh":       "m7",
	"major-seventh":       "maj7",
	"diminished":          "dim",
	"suspended-fourth":    "sus4",
	"suspended-second":    "sus2",
	"augmented":           "aug",
	"half-diminished":     "m7b5",
	"minor-major-seventh": "m(maj7)",
	"diminished-seventh":  "dim7",
	"augmented-seventh":   "7#5",
	"major-sixth":         "6",
	"minor-sixth":         "m6",
	"dominant-ninth":      "9",
	"major-ninth":         "maj9",
	"minor-ninth":         "m9",
	"dominant-11th":       "11",
	"dominant-13th":       "13",
	"power":               "5",
}

// harmonyToChordString converts a <harmony> (root + kind + bass) to a short chord symbol, e.g.
// "Am7" or "D7/F#". It returns "" for "no chord".
func harmonyToChordString(h mxHarmony) string {
	kind := strings.TrimSpace(h.Kind.Value)
	if h.Root.RootStep == "" || kind == "none" {
		return ""
	}
	chord := h.Root.RootStep + accidental(h.Root.RootAlter) + mxKindSuffix[kind]
	if h.Bass != nil && h.Bass.Step != "" {
		chord += "/" + h.Bass.Step + accidental(h.Bass.Alter)
	}
	return chord
}

func accidental(alter float64) string {
	switch {
	case alter > 0:
		return "#"
	case alter < 0:
		return "b"
	default:
		return ""
	}
}

// fifthsToKeyName approximates the name of the key from the circle of fifths (<fifths>); it uses
// the major key signature unless <mode> explicitly says "minor".
var fifthsMajorKeys = map[int]string{
	-7: "Cb", -6: "Gb", -5: "Db", -4: "Ab", -3: "Eb", -2: "Bb", -1: "F",
	0: "C", 1: "G", 2: "D", 3: "A", 4: "E", 5: "B", 6: "F#", 7: "C#",
}
var fifthsMinorKeys = map[int]string{
	-7: "Ab", -6: "Eb", -5: "Bb", -4: "F", -3: "C", -2: "G", -1: "D",
	0: "A", 1: "E", 2: "B", 3: "F#", 4: "C#", 5: "G#", 6: "D#", 7: "A#",
}

func fifthsToKeyName(fifths int, mode string) string {
	table := fifthsMajorKeys
	suffix := ""
	if strings.EqualFold(mode, "minor") {
		table = fifthsMinorKeys
		suffix = "m"
	}
	if name, ok := table[fifths]; ok {
		return name + suffix
	}
	return ""
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// --- Decoding structures for the subset of MusicXML used above ---

type mxScorePartwise struct {
	XMLName        xml.Name         `xml:"score-partwise"`
	Work           mxWork           `xml:"work"`
	MovementTitle  string           `xml:"movement-title"`
	Identification mxIdentification `xml:"identification"`
	PartList       mxPartList       `xml:"part-list"`
	Parts          []mxPart         `xml:"part"`
}

type mxWork struct {
	WorkTitle string `xml:"work-title"`
}

type mxIdentification struct {
	Creators []mxCreator `xml:"creator"`
}

type mxCreator struct {
	Type string `xml:"type,attr"`
	Name string `xml:",chardata"`
}

// creatorName picks the most relevant credit for display: composer, then lyricist, then arranger;
// without any of them, the first <creator>.
func (id mxIdentification) creatorName() string {
	for _, kind := range []string{"composer", "lyricist", "arranger"} {
		for _, c := range id.Creators {
			if name := strings.TrimSpace(c.Name); c.Type == kind && name != "" {
				return name
			}
		}
	}
	if len(id.Creators) > 0 {
		return strings.TrimSpace(id.Creators[0].Name)
	}
	return ""
}

// collapseWhitespace reduces any sequence of spaces/line breaks to a single space. Some score
// exporters (e.g. MuseScore) put credits with line breaks inside a single <creator>/<work-title>.
// Without this, the title/artist become multi-line text that runs over other rows on screens that
// show one song per row (e.g. the GUI selection list).
func collapseWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

type mxPartList struct {
	ScoreParts []mxScorePart `xml:"score-part"`
}

type mxScorePart struct {
	ID       string `xml:"id,attr"`
	PartName string `xml:"part-name"`

	Instruments []mxScoreInstrument `xml:"score-instrument"`
	Midi        []mxMidiInstrument  `xml:"midi-instrument"`
}

type mxScoreInstrument struct {
	ID   string `xml:"id,attr"`
	Name string `xml:"instrument-name"`
}

// mxMidiInstrument says how to play an instrument of the part. All numbers start at 1.
type mxMidiInstrument struct {
	ID        string `xml:"id,attr"`
	Channel   int    `xml:"midi-channel"`
	Program   int    `xml:"midi-program"`
	Unpitched int    `xml:"midi-unpitched"`
}

type mxPart struct {
	ID       string      `xml:"id,attr"`
	Measures []mxMeasure `xml:"measure"`
}

// mxMeasureItem is a child of <measure> (note, chord, attributes or tempo), keeping the original
// order of the document, which is essential to know which chord/tempo was in force at the moment of
// each note. Exactly one of the fields is non-nil.
type mxMeasureItem struct {
	Note       *mxNote
	Harmony    *mxHarmony
	Attributes *mxAttributes
	Sound      *mxSound
	Backup     *mxBackup
	Forward    *mxForward
	Direction  *mxDirection
	Barline    *mxBarline
}

type mxMeasure struct {
	Items []mxMeasureItem
}

// UnmarshalXML decodes <measure> token by token (instead of using struct fields tagged by name)
// because the standard encoding/xml would lose the relative order of elements with different names
// (<attributes>, <harmony>, <note>, <direction>), and that order determines, for example, whether a
// chord applies from the next note or from the previous one.
func (m *mxMeasure) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	for {
		tok, err := d.Token()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}

		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "note":
				var n mxNote
				if err := d.DecodeElement(&n, &t); err != nil {
					return err
				}
				m.Items = append(m.Items, mxMeasureItem{Note: &n})
			case "harmony":
				var h mxHarmony
				if err := d.DecodeElement(&h, &t); err != nil {
					return err
				}
				m.Items = append(m.Items, mxMeasureItem{Harmony: &h})
			case "attributes":
				var a mxAttributes
				if err := d.DecodeElement(&a, &t); err != nil {
					return err
				}
				m.Items = append(m.Items, mxMeasureItem{Attributes: &a})
			case "direction":
				var dir mxDirection
				if err := d.DecodeElement(&dir, &t); err != nil {
					return err
				}
				m.Items = append(m.Items, mxMeasureItem{Direction: &dir})
			case "sound":
				var snd mxSound
				if err := d.DecodeElement(&snd, &t); err != nil {
					return err
				}
				m.Items = append(m.Items, mxMeasureItem{Sound: &snd})
			case "barline":
				var b mxBarline
				if err := d.DecodeElement(&b, &t); err != nil {
					return err
				}
				m.Items = append(m.Items, mxMeasureItem{Barline: &b})
			case "backup":
				var b mxBackup
				if err := d.DecodeElement(&b, &t); err != nil {
					return err
				}
				m.Items = append(m.Items, mxMeasureItem{Backup: &b})
			case "forward":
				var f mxForward
				if err := d.DecodeElement(&f, &t); err != nil {
					return err
				}
				m.Items = append(m.Items, mxMeasureItem{Forward: &f})
			default:
				if err := d.Skip(); err != nil {
					return err
				}
			}
		case xml.EndElement:
			if t.Name.Local == start.Name.Local {
				return nil
			}
		}
	}
}

type mxAttributes struct {
	Divisions float64      `xml:"divisions"`
	Key       *mxKeySig    `xml:"key"`
	Time      *mxTimeSig   `xml:"time"`
	Transpose *mxTranspose `xml:"transpose"`
}

// mxTranspose is the difference between the written note and the one that sounds, e.g. a guitar
// sounds an octave below.
type mxTranspose struct {
	Chromatic    float64 `xml:"chromatic"`
	OctaveChange int     `xml:"octave-change"`
}

func (t mxTranspose) semitones() int { return int(math.Round(t.Chromatic)) + 12*t.OctaveChange }

type mxKeySig struct {
	Fifths int    `xml:"fifths"`
	Mode   string `xml:"mode"`
}

type mxTimeSig struct {
	Beats    string `xml:"beats"`
	BeatType string `xml:"beat-type"`
}

type mxDirection struct {
	Sound *mxSound          `xml:"sound"`
	Types []mxDirectionType `xml:"direction-type"`
}

type mxDirectionType struct {
	Metronome *mxMetronome `xml:"metronome"`
	Segno     *struct{}    `xml:"segno"`
	Coda      *struct{}    `xml:"coda"`
	Dynamics  *mxMarks     `xml:"dynamics"`
	Wedge     *struct {
		Type string `xml:"type,attr"`
	} `xml:"wedge"`
}

// mxMarks lists elements identified only by their name, such as <p/> or <staccato/>.
type mxMarks struct {
	Items []mxMark `xml:",any"`
}

type mxMark struct {
	XMLName xml.Name
	Type    string `xml:"type,attr"`
	Value   string `xml:",chardata"`
}

func (m *mxMarks) names() []string {
	if m == nil {
		return nil
	}
	var out []string
	for _, item := range m.Items {
		out = append(out, item.XMLName.Local)
	}
	return out
}

type mxMetronome struct {
	BeatUnit  string     `xml:"beat-unit"`
	Dots      []struct{} `xml:"beat-unit-dot"`
	PerMinute string     `xml:"per-minute"`
}

// mxSound brings the performance instructions: tempo and the jumps (D.C., D.S., Coda, Fine).
type mxSound struct {
	Tempo    float64 `xml:"tempo,attr"`
	DaCapo   string  `xml:"dacapo,attr"`
	DalSegno string  `xml:"dalsegno,attr"`
	Segno    string  `xml:"segno,attr"`
	Coda     string  `xml:"coda,attr"`
	ToCoda   string  `xml:"tocoda,attr"`
	Fine     string  `xml:"fine,attr"`
	Dynamics float64 `xml:"dynamics,attr"` // % of the velocity of a "forte" (90)
}

type mxBarline struct {
	Repeat *struct {
		Direction string `xml:"direction,attr"`
		Times     int    `xml:"times,attr"`
	} `xml:"repeat"`
	Ending *struct {
		Number string `xml:"number,attr"`
		Type   string `xml:"type,attr"`
	} `xml:"ending"`
}

type mxHarmony struct {
	Root mxRoot  `xml:"root"`
	Kind mxKind  `xml:"kind"`
	Bass *mxBass `xml:"bass"`
}

type mxRoot struct {
	RootStep  string  `xml:"root-step"`
	RootAlter float64 `xml:"root-alter"`
}

type mxBass struct {
	Step  string  `xml:"bass-step"`
	Alter float64 `xml:"bass-alter"`
}

type mxKind struct {
	Value string `xml:",chardata"`
}

type mxNote struct {
	Rest     *struct{} `xml:"rest"`
	Chord    *struct{} `xml:"chord"`
	Grace    *struct{} `xml:"grace"`
	Pitch    *mxPitch  `xml:"pitch"`
	Duration float64   `xml:"duration"`
	Voice    string    `xml:"voice"`
	Tie      []mxTie   `xml:"tie"`
	Lyrics   []mxLyric `xml:"lyric"`

	Unpitched  *mxUnpitched `xml:"unpitched"`
	Instrument *struct {
		ID string `xml:"id,attr"`
	} `xml:"instrument"`
	Notations []mxNotations `xml:"notations"`
}

// mxUnpitched is a percussion note: the position on the staff says the piece, not a pitch.
type mxUnpitched struct {
	Step   string `xml:"display-step"`
	Octave int    `xml:"display-octave"`
}

type mxNotations struct {
	Articulations *mxMarks  `xml:"articulations"`
	Ornaments     *mxMarks  `xml:"ornaments"`
	Arpeggiate    *struct{} `xml:"arpeggiate"`
}

// mxBackup/mxForward implement MusicXML's "time cursor": <backup> rewinds the position (used to
// start the next voice/staff at the same moment), <forward> advances without sounding a note.
type mxBackup struct {
	Duration float64 `xml:"duration"`
}

type mxForward struct {
	Duration float64 `xml:"duration"`
}

type mxPitch struct {
	Step   string  `xml:"step"`
	Alter  float64 `xml:"alter"`
	Octave int     `xml:"octave"`
}

type mxTie struct {
	Type string `xml:"type,attr"`
}

// mxLyric is the syllable of a verse. Texts has more than one element when two syllables are sung
// on the same note (elision).
type mxLyric struct {
	Number   string   `xml:"number,attr"`
	Syllabic string   `xml:"syllabic"`
	Texts    []string `xml:"text"`
}

// elisionMarks are the arcs used to link two syllables sung on the same note ("que͜é"). Many fonts
// do not have them and they would appear as a square on screen.
var elisionMarks = strings.NewReplacer("\u035C", " ", "\u0361", " ", "\u203F", " ")

func (l mxLyric) text() string {
	return collapseWhitespace(elisionMarks.Replace(strings.Join(l.Texts, " ")))
}

// mxlContainer decodes META-INF/container.xml, the manifest that points to the main MusicXML
// document inside an .mxl file.
type mxlContainer struct {
	RootFiles []mxlRootFileEntry `xml:"rootfiles>rootfile"`
}

type mxlRootFileEntry struct {
	FullPath string `xml:"full-path,attr"`
}
