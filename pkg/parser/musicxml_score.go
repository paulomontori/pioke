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

// defaultTempo applies until the first tempo mark. It is the default of notation programs.
const defaultTempo = 120.0

// scoreNote is a pitched note, positioned in quarter notes from the start of the measure.
type scoreNote struct {
	start, dur float64
	midi       int
	name       string // e.g. "Bb3", already at the pitch it sounds
	voice      string // identifies the voice in the whole score
	part       string
	lyrics     []mxLyric
	tieStop    bool

	program, velocity, drum int // see model.Note and model.Track
	ornaments               ornaments
}

// scoreMeasure joins the content of a measure in every part.
type scoreMeasure struct {
	notes     []scoreNote
	length    float64 // in quarter notes
	tempos    []tempoMark
	harmonies []harmonyMark
	marks     jumpMarks

	startTempo float64 // tempo in force at the start of the measure
	startChord string  // chord in force at the start of the measure
	beat       float64 // duration of a beat, in quarter notes
	fullLength float64 // duration according to the time signature; 0 if unknown
	fifths     int     // key signature in force
}

type tempoMark struct{ at, bpm float64 }

type harmonyMark struct {
	at    float64
	chord string
}

// offsetMS converts a position in the measure to ms from its start, following the tempo changes
// along the way.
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

// translateScore fills in k from the score.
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

	b := karaokeBuilder{k: k, melody: melody, lastNote: -1, lastText: -1, tied: map[tieKey]noteRef{}, tracks: map[partTrack]int{}, partNames: map[string]string{"chords": "Chords"}}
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

// readMeasures reads every part, in document order.
func readMeasures(k *model.Karaoke, doc mxScorePartwise) []*scoreMeasure {
	var measures []*scoreMeasure
	dynamics := map[string]*partDynamics{}
	fifths := map[int]int{} // key signature changes, by measure
	for _, part := range doc.Parts {
		sounds := newPartSounds(doc.PartList, part.ID)
		dyn := &partDynamics{}
		dynamics[part.ID] = dyn
		divisions := 1.0
		transpose := 0
		var ending []int // open repeat ending
		for mi, src := range part.Measures {
			if mi == len(measures) {
				measures = append(measures, &scoreMeasure{})
			}
			m := measures[mi]
			pos, lastStart := 0.0, 0.0
			var grace []scoreNote // grace notes waiting for the main note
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
					if n.Grace != nil { // takes no time in the measure: it plays along with the next note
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

	starts := make([]float64, len(measures)) // start of each measure, in quarter notes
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

// newScoreNote converts a pitched note. velocity holds, for now, only what the accents add;
// readMeasures adds the dynamics of the part later.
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
	if d.Sound != nil { // after the metronome: when both exist, the <sound> is used
		m.applySound(d.Sound, at)
	}
}

// setTempo registers a tempo, replacing another at the same point (the same mark often appears in
// several parts).
func (m *scoreMeasure) setTempo(at, bpm float64) {
	for i := range m.tempos {
		if math.Abs(m.tempos[i].at-at) < 1e-6 {
			m.tempos[i].bpm = bpm
			return
		}
	}
	m.tempos = append(m.tempos, tempoMark{at, bpm})
}

// quartersPerMinute converts a mark like "♩. = 60" to quarter notes per minute.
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

// beatOf returns the duration of a beat and of the measure, in quarter notes. Compound meters (6/8,
// 9/8, 12/8) have beats of three eighth notes.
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

// melodyVoice picks the sung voice: the one with the most lyric syllables. In a score without
// lyrics, it is the first voice of the part with a suggestive name (see selectMelodyPart).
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

// addChordAccompaniment creates an accompaniment from the chords, for scores that only have a
// melody: bass on the strong beat and chord on the others. Without it the song is unrecognizable.
func addChordAccompaniment(measures []*scoreMeasure) {
	for _, m := range measures {
		// Incomplete measure (pickup): the melody comes in alone.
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
				m.notes = append(m.notes, scoreNote{start: at, dur: min(m.beat, m.length-at), midi: midi, name: synth.NoteName(midi), voice: "chords", part: "chords", program: program, velocity: defaultVelocity})
			}
		}
	}
}

// karaokeBuilder builds the song measure by measure, in playing order.
type karaokeBuilder struct {
	k         *model.Karaoke
	melody    string // the sung voice
	partNames map[string]string
	nowMS     float64

	lastNote int // index in k.Melody, or -1
	lastText int // index in k.Lyrics, or -1
	chord    model.Chord
	tracks   map[partTrack]int // index in k.Tracks
	tied     map[tieKey]noteRef
}

// partTrack identifies a track: each part becomes one per instrument.
type partTrack struct {
	part    string
	program int
	drums   bool
}

type tieKey struct {
	voice string
	midi  int
}

// noteRef points to an accompaniment note by indexes, which stay valid when the slices grow.
type noteRef struct{ track, note int }

// add appends a measure; visit is how many times it has played, counting this one.
func (b *karaokeBuilder) add(m *scoreMeasure, visit int) {
	startMS := b.nowMS
	b.nowMS += m.offsetMS(m.length)
	// The times are always rounded from the absolute position, so that the error does not build up.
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
	b.k.DurationMS = int64(math.Round(b.nowMS)) // empty measures at the end do not count

	notes := slices.Clone(m.notes)
	slices.SortStableFunc(notes, func(x, y scoreNote) int {
		return cmp.Or(cmp.Compare(x.start, y.start), cmp.Compare(y.midi, x.midi))
	})
	melodyStart := math.Inf(-1)
	for _, n := range notes {
		start, end := abs(n.start), abs(n.start+n.dur)
		if n.drum == 0 && n.voice == b.melody && n.start > melodyStart+1e-6 {
			// If the melody brings a chord, the highest note is the sung one (the sorting puts it
			// first); the others accompany.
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

// setChord changes the chord in force; empty ends the previous one.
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
	// The chords of empty measures at the end do not count.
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
		// Note tied to the previous one: it prolongs that note and its syllable, without a new
		// attack.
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
			// The space between words is put at the end of the previous syllable: only here is it
			// known where a word ends.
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

// verseText picks the syllable of the right verse: on the second pass through the measure, the
// second verse, and so on. Without a verse for the pass, it repeats the last one there is.
// startsWord tells whether it starts a word.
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
