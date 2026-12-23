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

	"pioke/pkg/songfile"
)

// ParseMusicXML lê um arquivo MusicXML em texto puro (.musicxml/.xml partwise) e o converte
// para songfile.Song. Para o formato comprimido (.mxl), use ParseMXL.
//
// O que é tocado:
//   - Todas as partes, pautas, vozes e notas de acorde de um <score-partwise>, já na altura em que
//     soam (<transpose>). A melodia cantada vira Syllables; todo o resto vira Accompaniment. Ver
//     melodyVoice para como a melodia é escolhida.
//   - Os compassos na ordem de execução: repetições, casas de 1ª e 2ª vez, D.C., D.S., Coda e Fine
//     (ver playOrder). Cada <measure> tocado vira um songfile.TimelineEvent, e a cada passagem a
//     letra usa a estrofe correspondente.
//   - O andamento (<sound tempo="…"> ou marca de metrônomo) vigente em cada ponto. Sem nenhum, vale
//     120, como nos programas de partitura.
//   - Se a partitura só tem melodia e cifras (<harmony>), um acompanhamento simples gerado a partir
//     das cifras (ver addChordAccompaniment).
//
// Notas de percussão sem altura definida, apojaturas, dinâmica e articulação são ignoradas.
func ParseMusicXML(filePath string) (*songfile.Song, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("erro ao ler arquivo MusicXML: %w", err)
	}
	return parseMusicXMLBytes(data, titleFromPath(filePath))
}

// titleFromPath é o título usado quando a partitura não informa um.
func titleFromPath(path string) string {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return collapseWhitespace(strings.NewReplacer("_", " ", "-", " ").Replace(name))
}

// ParseMXL lê um arquivo MusicXML comprimido (.mxl — um ZIP contendo META-INF/container.xml
// e o documento score-partwise) e o converte para songfile.Song, reaproveitando a mesma lógica
// de ParseMusicXML sobre o XML descompactado.
func ParseMXL(filePath string) (*songfile.Song, error) {
	zr, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("erro ao abrir arquivo .mxl (zip): %w", err)
	}
	defer zr.Close()

	rootName := mxlRootFile(zr.File)
	if rootName == "" {
		return nil, fmt.Errorf(".mxl sem nenhum documento MusicXML reconhecível")
	}

	var root *zip.File
	for _, f := range zr.File {
		if f.Name == rootName {
			root = f
			break
		}
	}
	if root == nil {
		return nil, fmt.Errorf(".mxl: arquivo raiz declarado (%s) não encontrado dentro do zip", rootName)
	}

	rc, err := root.Open()
	if err != nil {
		return nil, fmt.Errorf("erro ao abrir %s dentro do .mxl: %w", rootName, err)
	}
	defer rc.Close()

	data, err := io.ReadAll(rc)
	if err != nil {
		return nil, fmt.Errorf("erro ao ler %s dentro do .mxl: %w", rootName, err)
	}

	return parseMusicXMLBytes(data, titleFromPath(filePath))
}

// mxlRootFile determina qual entrada do .mxl é o documento MusicXML principal: lê o manifesto
// META-INF/container.xml quando presente (como definido pelo formato .mxl), e cai para a
// primeira entrada .xml/.musicxml fora de META-INF/ caso o manifesto esteja ausente ou inválido.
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

func parseMusicXMLBytes(data []byte, fallbackTitle string) (*songfile.Song, error) {
	dec, err := newXMLDecoder(data)
	if err != nil {
		return nil, fmt.Errorf("erro ao decodificar MusicXML: %w", err)
	}
	var doc mxScorePartwise
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("erro ao decodificar MusicXML: %w", err)
	}
	if len(doc.Parts) == 0 {
		return nil, fmt.Errorf("MusicXML sem nenhuma <part>")
	}

	s := &songfile.Song{
		// Quando há os dois, <movement-title> é a música e <work-title> a coleção (ex: "Op.52").
		Title:  collapseWhitespace(firstNonEmpty(doc.MovementTitle, doc.Work.WorkTitle, fallbackTitle)),
		Artist: collapseWhitespace(doc.Identification.creatorName()),
	}
	buildTimeline(s, doc)
	return s, nil
}

// newXMLDecoder prepara a leitura de documentos em UTF-8, UTF-16 e ISO-8859-1; os dois últimos são
// usados por programas de partitura mais antigos, e o encoding/xml só entende UTF-8.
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
		case "utf-16", "utf16": // já convertido acima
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
			return nil, fmt.Errorf("codificação não suportada: %s", charset)
		}
	}
	return dec, nil
}

// selectMelodyPart escolhe a <part> mais provável de conter a melodia cantada: procura por um
// nome sugestivo ("voice", "vocal", "melody"/"melodia", "lead") em <part-name>, e cai para a
// primeira parte do arquivo se nenhuma corresponder.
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

// pitchName converte <pitch> (step + alter + octave) para a notação científica usada em
// synth.NoteNameToFrequency (ex: "G4", "C#5", "Bb3").
func pitchName(p *mxPitch) string {
	if p == nil {
		return ""
	}
	name := p.Step
	// Alterações de quarto de tom são arredondadas para o semitom mais próximo.
	switch alter := int(math.Round(p.Alter)); {
	case alter > 0:
		name += strings.Repeat("#", alter)
	case alter < 0:
		name += strings.Repeat("b", -alter)
	}
	return fmt.Sprintf("%s%d", name, p.Octave)
}

// mxKindSuffix mapeia o <kind> padronizado do MusicXML para o sufixo curto de cifra
// reconhecido por synth.GetChordFrequencies. "kind" desconhecido cai para maior (sem sufixo).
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

// harmonyToChordString converte um <harmony> (root + kind + bass) para uma cifra curta, ex: "Am7" ou
// "D7/F#". Retorna "" para "sem acorde".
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

// fifthsToKeyName aproxima o nome do tom a partir do círculo de quintas (<fifths>); usa a
// armadura maior salvo quando <mode> indica "minor" explicitamente.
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

// --- Estruturas de decodificação do subconjunto de MusicXML usado acima ---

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

// creatorName escolhe o crédito mais relevante para exibição: compositor, depois letrista, depois
// arranjador; sem nenhum deles, o primeiro <creator>.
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

// collapseWhitespace reduz qualquer sequência de espaços/quebras de linha a um único espaço.
// Alguns exportadores de partitura (ex: MuseScore) colocam créditos com quebra de linha dentro de
// um único <creator>/<work-title> — sem isso, título/artista viram texto multi-linha que atropela
// outras linhas em telas que exibem uma música por linha (ex: a lista de seleção da GUI).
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

// mxMidiInstrument diz como tocar um instrumento da parte. Todos os números começam em 1.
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

// mxMeasureItem representa um filho de <measure> (nota, cifra, atributos ou andamento),
// preservando a ordem original do documento — essencial para saber qual cifra/andamento
// valia no instante de cada nota. Exatamente um dos campos é não-nulo.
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

// UnmarshalXML decodifica <measure> token a token (em vez de usar campos struct com tag por
// nome) porque o encoding/xml padrão perderia a ordem relativa entre elementos de nomes
// diferentes (<attributes>, <harmony>, <note>, <direction>) — e essa ordem é o que determina,
// por exemplo, se uma cifra vale a partir da nota seguinte ou da anterior.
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

// mxTranspose é a diferença entre a nota escrita e a que soa, ex: violão soa uma oitava abaixo.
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

// mxMarks lista elementos identificados só pelo nome, como <p/> ou <staccato/>.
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

// mxSound traz as instruções de execução: andamento e os saltos (D.C., D.S., Coda, Fine).
type mxSound struct {
	Tempo    float64 `xml:"tempo,attr"`
	DaCapo   string  `xml:"dacapo,attr"`
	DalSegno string  `xml:"dalsegno,attr"`
	Segno    string  `xml:"segno,attr"`
	Coda     string  `xml:"coda,attr"`
	ToCoda   string  `xml:"tocoda,attr"`
	Fine     string  `xml:"fine,attr"`
	Dynamics float64 `xml:"dynamics,attr"` // % da intensidade de um "forte" (90)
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

// mxUnpitched é uma nota de percussão: a posição na pauta indica a peça, não uma altura.
type mxUnpitched struct {
	Step   string `xml:"display-step"`
	Octave int    `xml:"display-octave"`
}

type mxNotations struct {
	Articulations *mxMarks  `xml:"articulations"`
	Ornaments     *mxMarks  `xml:"ornaments"`
	Arpeggiate    *struct{} `xml:"arpeggiate"`
}

// mxBackup/mxForward implementam o "cursor de tempo" do MusicXML: <backup> rebobina a posição
// (usado para começar a próxima voz/pauta no mesmo instante), <forward> avança sem soar nota.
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

// mxLyric é a sílaba de uma estrofe. Texts tem mais de um elemento quando duas sílabas são cantadas
// na mesma nota (elisão).
type mxLyric struct {
	Number   string   `xml:"number,attr"`
	Syllabic string   `xml:"syllabic"`
	Texts    []string `xml:"text"`
}

// elisionMarks são os arcos usados para ligar duas sílabas cantadas na mesma nota ("que͜é"). Não
// existem em boa parte das fontes e apareceriam como um quadrado na tela.
var elisionMarks = strings.NewReplacer("\u035C", " ", "\u0361", " ", "\u203F", " ")

func (l mxLyric) text() string {
	return collapseWhitespace(elisionMarks.Replace(strings.Join(l.Texts, " ")))
}

// mxlContainer decodifica META-INF/container.xml, o manifesto que aponta para o documento
// MusicXML principal dentro de um arquivo .mxl.
type mxlContainer struct {
	RootFiles []mxlRootFileEntry `xml:"rootfiles>rootfile"`
}

type mxlRootFileEntry struct {
	FullPath string `xml:"full-path,attr"`
}
