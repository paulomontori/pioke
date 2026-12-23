package parser

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"pioke/pkg/model"
	"pioke/pkg/synth"
)

// defaultTempo vale até a primeira marca de andamento. É o padrão dos programas de partitura.
const defaultTempo = 120.0

// scoreNote é uma nota com altura, posicionada em semínimas a partir do início do compasso.
type scoreNote struct {
	start, dur float64
	midi       int
	name       string // ex: "Bb3", já na altura em que soa
	voice      string // identifica a voz na partitura inteira
	part       string
	lyrics     []mxLyric
	tieStop    bool

	program, velocity, drum int // ver model.Note e model.Track
	ornaments               ornaments
}

// scoreMeasure junta o conteúdo de um compasso em todas as partes.
type scoreMeasure struct {
	notes     []scoreNote
	length    float64 // em semínimas
	tempos    []tempoMark
	harmonies []harmonyMark
	marks     jumpMarks

	startTempo float64 // andamento em vigor no início do compasso
	startChord string  // cifra em vigor no início do compasso
	beat       float64 // duração de um tempo, em semínimas
	fullLength float64 // duração segundo a fórmula de compasso; 0 se desconhecida
	fifths     int     // armadura em vigor
}

type tempoMark struct{ at, bpm float64 }

type harmonyMark struct {
	at    float64
	chord string
}

// offsetMS converte uma posição do compasso em ms desde o início dele, seguindo as mudanças de
// andamento no caminho.
func (m *scoreMeasure) offsetMS(at float64) float64 {
	ms, pos, bpm := 0.0, 0.0, m.startTempo
	for _, t := range m.tempos {
		if t.at >= at {
			break
		}
		ms += (t.at - pos) * 60000 / bpm
		pos, bpm = t.at, t.bpm
	}
	return ms + (at-pos)*60000/bpm
}

func (m *scoreMeasure) chordAt(at float64) string {
	chord := m.startChord
	for _, h := range m.harmonies {
		if h.at > at+1e-6 {
			break
		}
		chord = h.chord
	}
	return chord
}

// translateScore preenche k a partir da partitura.
func translateScore(k *model.Karaoke, doc mxScorePartwise) {
	measures := readMeasures(k, doc)

	marks := make([]jumpMarks, len(measures))
	hasAccompaniment := false
	melody := melodyVoice(doc, measures)
	for i, m := range measures {
		marks[i] = m.marks
		hasAccompaniment = hasAccompaniment || slices.ContainsFunc(m.notes, func(n scoreNote) bool { return n.voice != melody && n.drum == 0 })
	}
	for _, m := range measures {
		m.playOrnaments(melody)
	}
	if !hasAccompaniment {
		addChordAccompaniment(measures)
	}

	b := karaokeBuilder{k: k, melody: melody, lastNote: -1, lastText: -1, tied: map[tieKey]noteRef{}, tracks: map[partTrack]int{}, partNames: map[string]string{"cifras": "Cifras"}}
	for _, p := range doc.PartList.ScoreParts {
		b.partNames[p.ID] = collapseWhitespace(p.PartName)
	}
	visits := make([]int, len(measures))
	for _, i := range playOrder(marks) {
		visits[i]++
		b.add(measures[i], visits[i])
	}
	b.finish()
}

// readMeasures lê todas as partes, na ordem do documento.
func readMeasures(k *model.Karaoke, doc mxScorePartwise) []*scoreMeasure {
	var measures []*scoreMeasure
	dynamics := map[string]*partDynamics{}
	fifths := map[int]int{} // mudanças de armadura, por compasso
	for _, part := range doc.Parts {
		sounds := newPartSounds(doc.PartList, part.ID)
		dyn := &partDynamics{}
		dynamics[part.ID] = dyn
		divisions := 1.0
		transpose := 0
		var ending []int // casa de repetição aberta
		for mi, src := range part.Measures {
			if mi == len(measures) {
				measures = append(measures, &scoreMeasure{})
			}
			m := measures[mi]
			pos, lastStart := 0.0, 0.0
			var grace []scoreNote // apojaturas à espera da nota principal
			endingCloses := false
			for _, item := range src.Items {
				switch {
				case item.Attributes != nil:
					a := item.Attributes
					if a.Divisions > 0 {
						divisions = a.Divisions
					}
					if a.Transpose != nil {
						transpose = a.Transpose.semitones()
					}
					if a.Key != nil && transpose == 0 {
						if k.Key == "" {
							k.Key = fifthsToKeyName(a.Key.Fifths, a.Key.Mode)
						}
						fifths[mi] = a.Key.Fifths
					}
					if a.Time != nil && a.Time.Beats != "" {
						if k.TimeSig == "" {
							k.TimeSig = fmt.Sprintf("%s/%s", a.Time.Beats, a.Time.BeatType)
						}
						m.beat, m.fullLength = beatOf(a.Time)
					}
				case item.Sound != nil:
					m.applySound(item.Sound, pos)
				case item.Direction != nil:
					m.applyDirection(item.Direction, pos)
					dyn.read(item.Direction, mi, pos)
				case item.Harmony != nil:
					m.harmonies = append(m.harmonies, harmonyMark{pos, harmonyToChordString(*item.Harmony)})
				case item.Backup != nil:
					pos = max(pos-item.Backup.Duration/divisions, 0)
				case item.Forward != nil:
					pos += item.Forward.Duration / divisions
				case item.Barline != nil:
					if r := item.Barline.Repeat; r != nil {
						if r.Direction == "forward" {
							m.marks.repeatStart = true
						} else {
							m.marks.repeatEnd = true
							m.marks.repeatTimes = r.Times
						}
					}
					if e := item.Barline.Ending; e != nil {
						if e.Type == "start" {
							ending = parseEndingNumbers(e.Number)
						} else {
							endingCloses = true
						}
					}
				case item.Note != nil:
					n := item.Note
					if n.Grace != nil { // não ocupa tempo no compasso: toca junto da nota seguinte
						if note, ok := newScoreNote(n, transpose); ok {
							note.velocity = 0
							grace = append(grace, note)
						}
						continue
					}
					dur := n.Duration / divisions
					start := pos
					if n.Chord != nil {
						start = lastStart
					} else {
						lastStart = pos
						pos += dur
					}
					m.length = max(m.length, start+dur)
					if n.Rest != nil || dur <= 0 {
						continue
					}
					note, ok := newScoreNote(n, transpose)
					if ok = sounds.apply(&note, n, ok); ok {
						note.start, note.dur = start, dur
						if n.Chord == nil {
							note.ornaments.grace, grace = grace, nil
						}
						note.part = part.ID
						note.voice = part.ID + "/" + firstNonEmpty(n.Voice, "1")
						m.notes = append(m.notes, note)
					}
				}
				m.length = max(m.length, pos)
			}
			if ending != nil {
				m.marks.ending = ending
			}
			if endingCloses {
				ending = nil
			}
		}
	}

	starts := make([]float64, len(measures)) // início de cada compasso, em semínimas
	for i := 1; i < len(measures); i++ {
		starts[i] = starts[i-1] + measures[i-1].length
	}
	for _, d := range dynamics {
		d.resolve(starts)
	}
	key := 0
	for mi, m := range measures {
		if f, ok := fifths[mi]; ok {
			key = f
		}
		m.fifths = key
		for i := range m.notes {
			n := &m.notes[i]
			n.velocity = clampVelocity(dynamics[n.part].at(starts[mi]+n.start) + float64(n.velocity))
		}
	}

	tempo, chord := defaultTempo, ""
	beat, full := 1.0, 0.0
	for _, m := range measures {
		slices.SortStableFunc(m.tempos, func(a, b tempoMark) int { return cmp.Compare(a.at, b.at) })
		slices.SortStableFunc(m.harmonies, func(a, b harmonyMark) int { return cmp.Compare(a.at, b.at) })
		m.startTempo, m.startChord = tempo, chord
		if len(m.tempos) > 0 {
			tempo = m.tempos[len(m.tempos)-1].bpm
		}
		if len(m.harmonies) > 0 {
			chord = m.harmonies[len(m.harmonies)-1].chord
		}
		if m.beat > 0 {
			beat, full = m.beat, m.fullLength
		}
		m.beat, m.fullLength = beat, full
	}
	return measures
}

// newScoreNote converte uma nota com altura. velocity guarda, por enquanto, só o acréscimo dos
// acentos; readMeasures soma a dinâmica do trecho depois.
func newScoreNote(n *mxNote, transpose int) (scoreNote, bool) {
	orn, accent := readOrnaments(n)
	if n.Pitch == nil {
		return scoreNote{lyrics: n.Lyrics, tieStop: hasTieStop(n.Tie), ornaments: orn, velocity: accent}, false
	}
	name := pitchName(n.Pitch)
	freq, ok := synth.NoteNameToFrequency(name)
	if !ok {
		return scoreNote{}, false
	}
	midi := synth.FrequencyToNote(freq)
	if transpose != 0 {
		midi += transpose
		name = synth.NoteName(midi)
	}
	return scoreNote{midi: midi, name: name, lyrics: n.Lyrics, tieStop: hasTieStop(n.Tie), ornaments: orn, velocity: accent}, true
}

func (m *scoreMeasure) applySound(snd *mxSound, at float64) {
	if snd.Tempo > 0 {
		m.setTempo(at, snd.Tempo)
	}
	m.marks.segno = m.marks.segno || snd.Segno != ""
	m.marks.coda = m.marks.coda || snd.Coda != ""
	m.marks.toCoda = m.marks.toCoda || snd.ToCoda != ""
	m.marks.fine = m.marks.fine || snd.Fine != ""
	m.marks.daCapo = m.marks.daCapo || snd.DaCapo == "yes"
	m.marks.dalSegno = m.marks.dalSegno || snd.DalSegno != ""
}

func (m *scoreMeasure) applyDirection(d *mxDirection, at float64) {
	for _, t := range d.Types {
		if t.Metronome != nil {
			if bpm := t.Metronome.quartersPerMinute(); bpm > 0 {
				m.setTempo(at, bpm)
			}
		}
		m.marks.segno = m.marks.segno || t.Segno != nil
	}
	if d.Sound != nil { // depois do metrônomo: quando os dois existem, vale o <sound>
		m.applySound(d.Sound, at)
	}
}

// setTempo registra um andamento, substituindo outro no mesmo ponto (a mesma marca costuma aparecer
// em várias partes).
func (m *scoreMeasure) setTempo(at, bpm float64) {
	for i := range m.tempos {
		if math.Abs(m.tempos[i].at-at) < 1e-6 {
			m.tempos[i].bpm = bpm
			return
		}
	}
	m.tempos = append(m.tempos, tempoMark{at, bpm})
}

// quartersPerMinute converte uma marca como "♩. = 60" em semínimas por minuto.
func (t mxMetronome) quartersPerMinute() float64 {
	unit, ok := map[string]float64{"whole": 4, "half": 2, "quarter": 1, "eighth": 0.5, "16th": 0.25}[t.BeatUnit]
	perMinute, err := strconv.ParseFloat(strings.Trim(t.PerMinute, " ca.~"), 64)
	if !ok || err != nil {
		return 0
	}
	extra := unit
	for range t.Dots {
		extra /= 2
		unit += extra
	}
	return unit * perMinute
}

// beatOf retorna a duração de um tempo e a do compasso, em semínimas. Compassos compostos (6/8,
// 9/8, 12/8) têm tempos de três colcheias.
func beatOf(t *mxTimeSig) (beat, full float64) {
	beats := 0
	for _, f := range strings.Split(t.Beats, "+") {
		n, err := strconv.Atoi(strings.TrimSpace(f))
		if err != nil {
			return 0, 0
		}
		beats += n
	}
	unit, err := strconv.Atoi(strings.TrimSpace(t.BeatType))
	if err != nil || unit <= 0 || beats <= 0 {
		return 0, 0
	}
	beat = 4 / float64(unit)
	full = beat * float64(beats)
	if unit >= 8 && beats > 3 && beats%3 == 0 {
		beat *= 3
	}
	return beat, full
}

// melodyVoice escolhe a voz cantada: a que tem mais sílabas de letra. Numa partitura sem letra, é a
// primeira voz da parte com nome sugestivo (ver selectMelodyPart).
func melodyVoice(doc mxScorePartwise, measures []*scoreMeasure) string {
	lyrics := map[string]int{}
	best, first := "", ""
	melodyPart := selectMelodyPart(doc).ID
	for _, m := range measures {
		for _, n := range m.notes {
			if n.drum > 0 {
				continue
			}
			if first == "" && n.part == melodyPart {
				first = n.voice
			}
			if len(n.lyrics) == 0 {
				continue
			}
			lyrics[n.voice]++
			if best == "" || lyrics[n.voice] > lyrics[best] {
				best = n.voice
			}
		}
	}
	if best != "" {
		return best
	}
	return first
}

// addChordAccompaniment cria um acompanhamento a partir das cifras, para partituras que só têm
// melodia: baixo no tempo forte e acorde nos demais. Sem ele a música fica irreconhecível.
func addChordAccompaniment(measures []*scoreMeasure) {
	for _, m := range measures {
		// Compasso incompleto (anacruse): a melodia entra sozinha.
		if m.beat <= 0 || m.length < m.fullLength-1e-6 {
			continue
		}
		beats := int(math.Round(m.length / m.beat))
		previous := ""
		for k := range beats {
			at := float64(k) * m.beat
			chord := m.chordAt(at)
			bass, upper, ok := synth.AccompanimentNotes(chord)
			if !ok {
				previous = ""
				continue
			}
			notes := upper
			if k == 0 || chord != previous || beats == 4 && k == 2 {
				notes = []int{bass}
			}
			if beats == 1 {
				notes = append([]int{bass}, upper...)
			}
			previous = chord
			for i, midi := range notes {
				program := programGuitar
				if midi == bass && i == 0 && notes[0] == bass {
					program = programBass
				}
				m.notes = append(m.notes, scoreNote{start: at, dur: min(m.beat, m.length-at), midi: midi, name: synth.NoteName(midi), voice: "cifras", part: "cifras", program: program, velocity: defaultVelocity})
			}
		}
	}
}

// karaokeBuilder monta a música compasso a compasso, na ordem de execução.
type karaokeBuilder struct {
	k         *model.Karaoke
	melody    string // a voz cantada
	partNames map[string]string
	nowMS     float64

	lastNote int // índice em k.Melody, ou -1
	lastText int // índice em k.Lyrics, ou -1
	chord    model.Chord
	tracks   map[partTrack]int // índice em k.Tracks
	tied     map[tieKey]noteRef
}

// partTrack identifica uma faixa: cada parte vira uma por instrumento.
type partTrack struct {
	part    string
	program int
	drums   bool
}

type tieKey struct {
	voice string
	midi  int
}

// noteRef aponta para uma nota do acompanhamento por índices, que continuam válidos quando os slices
// crescem.
type noteRef struct{ track, note int }

// add acrescenta um compasso; visit é quantas vezes ele já tocou, contando esta.
func (b *karaokeBuilder) add(m *scoreMeasure, visit int) {
	startMS := b.nowMS
	b.nowMS += m.offsetMS(m.length)
	// Os tempos são arredondados sempre a partir da posição absoluta, para o erro não acumular.
	abs := func(at float64) int64 { return int64(math.Round(startMS + m.offsetMS(at))) }

	b.setTempo(abs(0), m.startTempo)
	for _, t := range m.tempos {
		b.setTempo(abs(t.at), t.bpm)
	}
	b.setChord(abs(0), m.startChord)
	for _, h := range m.harmonies {
		b.setChord(abs(h.at), h.chord)
	}
	if len(m.notes) == 0 {
		return
	}
	b.k.DurationMS = int64(math.Round(b.nowMS)) // compassos vazios no fim não contam

	notes := slices.Clone(m.notes)
	slices.SortStableFunc(notes, func(x, y scoreNote) int {
		return cmp.Or(cmp.Compare(x.start, y.start), cmp.Compare(y.midi, x.midi))
	})
	melodyStart := math.Inf(-1)
	for _, n := range notes {
		start, end := abs(n.start), abs(n.start+n.dur)
		if n.drum == 0 && n.voice == b.melody && n.start > melodyStart+1e-6 {
			// Se a melodia traz um acorde, a nota mais aguda é a cantada (a ordenação a põe antes);
			// as outras acompanham.
			melodyStart = n.start
			b.addMelody(n, start, end, visit)
			continue
		}
		b.addAccompaniment(n, start, end)
	}
}

func (b *karaokeBuilder) setTempo(ms int64, bpm float64) {
	tempos := b.k.Tempos
	n := len(tempos)
	switch {
	case n > 0 && tempos[n-1].BPM == bpm:
	case n > 0 && tempos[n-1].StartMS == ms:
		tempos[n-1].BPM = bpm
	default:
		b.k.Tempos = append(tempos, model.Tempo{StartMS: ms, BPM: bpm})
	}
}

// setChord troca a cifra em vigor; vazia, encerra a anterior.
func (b *karaokeBuilder) setChord(ms int64, name string) {
	if name == b.chord.Name {
		return
	}
	if b.chord.DurationMS = ms - b.chord.StartMS; b.chord.Name != "" && b.chord.DurationMS > 0 {
		b.k.Chords = append(b.k.Chords, b.chord)
	}
	b.chord = model.Chord{StartMS: ms, Name: name}
}

func (b *karaokeBuilder) finish() {
	b.setChord(int64(math.Round(b.nowMS)), "")
	tidy(b.k)
	// As cifras de compassos vazios no fim não contam.
	b.k.Chords = slices.DeleteFunc(b.k.Chords, func(c model.Chord) bool { return c.StartMS >= b.k.DurationMS })
	if n := len(b.k.Chords); n > 0 {
		last := &b.k.Chords[n-1]
		last.DurationMS = min(last.DurationMS, b.k.DurationMS-last.StartMS)
	}
	for len(b.k.Tempos) > 1 && b.k.Tempos[len(b.k.Tempos)-1].StartMS >= b.k.DurationMS {
		b.k.Tempos = b.k.Tempos[:len(b.k.Tempos)-1]
	}
}

func (b *karaokeBuilder) addAccompaniment(n scoreNote, start, end int64) {
	id := partTrack{n.part, n.program, false}
	key := n.midi
	if n.drum > 0 {
		id = partTrack{n.part, 0, true}
		key = n.drum
		end = max(end, start+1)
	}
	tie := tieKey{n.voice, n.midi}
	if ref, ok := b.tied[tie]; ok && n.tieStop && n.drum == 0 {
		if previous := &b.k.Tracks[ref.track].Notes[ref.note]; abs64(previous.EndMS()-start) <= 2 {
			previous.DurationMS = end - previous.StartMS
			return
		}
	}
	if end <= start || key < 0 || key > 127 {
		return
	}
	i, ok := b.tracks[id]
	if !ok {
		i = len(b.k.Tracks)
		b.tracks[id] = i
		track := model.Track{Name: b.partNames[n.part], Drums: id.drums}
		if !id.drums {
			track.Program = min(max(n.program, 1), 128)
		}
		b.k.Tracks = append(b.k.Tracks, track)
	}
	t := &b.k.Tracks[i]
	t.Notes = append(t.Notes, model.Note{StartMS: start, DurationMS: end - start, Key: key, Velocity: velocityOr(n.velocity, defaultAccompanimentVelocity), Syllable: -1})
	if n.drum == 0 {
		b.tied[tie] = noteRef{i, len(t.Notes) - 1}
	}
}

func (b *karaokeBuilder) addMelody(n scoreNote, start, end int64, visit int) {
	k := b.k
	if k.MelodyProgram == 0 {
		k.MelodyProgram = n.program
	}
	if n.tieStop && b.lastNote >= 0 {
		// Nota ligada à anterior: prolonga a nota e a sílaba dela, sem novo ataque.
		if previous := &k.Melody[b.lastNote]; previous.Key == n.midi && abs64(previous.EndMS()-start) <= 2 {
			previous.DurationMS = end - previous.StartMS
			if i := previous.Syllable; i >= 0 {
				k.Lyrics[i].DurationMS = end - k.Lyrics[i].StartMS
			}
			return
		}
	}
	if end <= start || n.midi < 0 || n.midi > 127 {
		return
	}

	syllable := -1
	if text, startsWord := verseText(n.lyrics, visit); text != "" {
		if startsWord && b.lastText >= 0 {
			// O espaço entre palavras fica embutido no fim da sílaba anterior: só aqui se sabe onde uma
			// palavra acaba.
			if previous := &k.Lyrics[b.lastText]; !strings.HasSuffix(previous.Text, " ") {
				previous.Text += " "
			}
		}
		syllable = len(k.Lyrics)
		k.Lyrics = append(k.Lyrics, model.Syllable{StartMS: start, DurationMS: end - start, Text: text})
		b.lastText = syllable
	}
	b.lastNote = len(k.Melody)
	k.Melody = append(k.Melody, model.Note{StartMS: start, DurationMS: end - start, Key: n.midi, Velocity: velocityOr(n.velocity, defaultMelodyVelocity), Syllable: syllable})
}

// verseText escolhe a sílaba da estrofe certa: na segunda passagem pelo compasso, a segunda estrofe,
// e assim por diante. Sem uma estrofe para a passagem, repete a última que existe. startsWord indica
// se ela começa uma palavra.
func verseText(lyrics []mxLyric, visit int) (text string, startsWord bool) {
	var chosen *mxLyric
	for i := range lyrics {
		number, err := strconv.Atoi(lyrics[i].Number)
		if err != nil {
			number = i + 1
		}
		if number <= visit || chosen == nil {
			chosen = &lyrics[i]
		}
	}
	if chosen == nil {
		return "", false
	}
	return chosen.text(), chosen.Syllabic != "middle" && chosen.Syllabic != "end"
}

func abs64(v int64) int64 { return max(v, -v) }
