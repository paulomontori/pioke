package parser

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	"pioke/pkg/synth"
)

const (
	defaultVelocity = 80 // "mf"

	// Instrumentos General MIDI (1 a 128) usados quando a partitura não diz qual.
	programPiano  = 1
	programGuitar = 25
	programBass   = 33
	programVoice  = 54

	drumChannel = 10
)

// partSounds sabe com que instrumento tocar as notas de uma parte.
type partSounds struct {
	byID     map[string]mxMidiInstrument
	fallback mxMidiInstrument
}

func newPartSounds(list mxPartList, partID string) partSounds {
	s := partSounds{byID: map[string]mxMidiInstrument{}}
	for _, sp := range list.ScoreParts {
		if sp.ID != partID {
			continue
		}
		name := sp.PartName
		pieces := map[string]string{}
		for _, inst := range sp.Instruments {
			name += " " + inst.Name
			pieces[inst.ID] = inst.Name
		}
		s.fallback = mxMidiInstrument{Program: programByName(name)}
		for i, midi := range sp.Midi {
			if midi.Program == 0 && midi.Channel != drumChannel {
				midi.Program = s.fallback.Program
			}
			if midi.Channel == drumChannel && !slices.Contains(drumKits, midi.Program) {
				if key := drumByName(pieces[midi.ID]); key > 0 {
					midi.Unpitched = key + 1
				}
			}
			s.byID[midi.ID] = midi
			if i == 0 {
				s.fallback = midi
			}
		}
	}
	return s
}

// apply define o instrumento da nota. pitched diz se ela tem altura; retorna false se ela não puder
// ser tocada.
func (s partSounds) apply(note *scoreNote, n *mxNote, pitched bool) bool {
	inst := s.fallback
	if n.Instrument != nil {
		if found, ok := s.byID[n.Instrument.ID]; ok {
			inst = found
		}
	}
	if n.Unpitched == nil && inst.Channel != drumChannel {
		note.program = inst.Program
		return pitched
	}

	// Percussão: o arquivo costuma dizer a peça; sem isso, vale a posição na pauta de bateria.
	switch {
	case inst.Unpitched > 0:
		note.drum = inst.Unpitched - 1
	case n.Unpitched != nil:
		note.drum = drumByStaffPosition[n.Unpitched.Step+strconv.Itoa(n.Unpitched.Octave)]
	default:
		note.drum = note.midi
	}
	note.midi, note.name = 0, ""
	return note.drum > 0
}

// drumKits são os programas General MIDI do canal de bateria (1 a 128) em que cada tecla é a peça
// padrão; 0 é quando o arquivo não informa. Os outros são kits próprios de um programa, como os de
// fanfarra que o MuseScore usa para zabumba e bumbos de marcha, em que a tecla 49 pode ser um bumbo, e
// não um prato.
var drumKits = []int{0, 1, 9, 17, 25, 26, 33, 41, 49}

// drumByName deduz a peça da bateria pelo nome dela; retorna 0 se não souber.
func drumByName(name string) int {
	name = strings.ToLower(name)
	for _, e := range []struct {
		keyword string
		key     int
	}{
		{"rim", 37}, {"stick", 37}, {"click", 37},
		{"bass drum 1", 36}, {"bass drum 2", 41}, {"bass drum 3", 43}, {"bass drum 4", 45}, {"bass drum 5", 47},
		{"bass", 36}, {"bumbo", 36}, {"kick", 36}, {"zabumba", 36}, {"simultaneous", 36},
		{"snare", 38}, {"caixa", 38}, {"hi-hat", 42}, {"ride", 51}, {"cymbal", 49}, {"prato", 49},
		{"tom", 45}, {"tenor", 45}, {"cowbell", 56}, {"triangle", 81}, {"triângulo", 81},
	} {
		if strings.Contains(name, e.keyword) {
			return e.key
		}
	}
	return 0
}

// drumByStaffPosition é a convenção mais comum de escrita para bateria.
var drumByStaffPosition = map[string]int{
	"D4": 44, "E4": 35, "F4": 36, "A4": 43, "C5": 38, "D5": 47, "E5": 48, "F5": 51, "G5": 42, "A5": 49, "B5": 57,
}

// programByName deduz o instrumento pelo nome da parte. A primeira palavra-chave encontrada vale,
// então as mais específicas vêm antes.
func programByName(name string) int {
	name = strings.ToLower(name)
	for _, e := range []struct {
		keywords string
		program  int
	}{
		{"contrabass double upright contrabaixo baixolão", 33},
		{"bass guitar|electric bass|baixo elétrico|e-bass", 34},
		{"violoncel cello", 43},
		{"violão violao guitar guitarra cavaquinho cavaco ukulele bandolim mandolin banjo", 25},
		{"viola", 42},
		{"violino violin fiddle rabeca", 41},
		{"clarinet", 72}, {"flauta flute flöte piccolo recorder", 74}, {"oboe oboé", 69}, {"fagote bassoon", 71},
		{"sax", 66}, {"trompete trumpet", 57}, {"trombone", 58}, {"tuba", 59}, {"trompa horn", 61},
		{"strings cordas", 49}, {"cravo harpsichord cembalo", 7}, {"harpa harp", 47}, {"accordion acordeon sanfona", 22}, {"harmonica gaita", 23},
		{"organ órgão", 17}, {"baixo", 34},
		{"soprano alto tenor baritone bass voice vocal voz canto coro choir melody melodia lead gesang singstimme", programVoice},
	} {
		sep := " "
		if strings.Contains(e.keywords, "|") {
			sep = "|"
		}
		for _, k := range strings.Split(e.keywords, sep) {
			if strings.Contains(name, k) {
				return e.program
			}
		}
	}
	return programPiano
}

// dynamicLevels converte marcas de dinâmica em intensidade.
var dynamicLevels = map[string]int{
	"pppp": 22, "ppp": 30, "pp": 40, "p": 53, "mp": 67, "mf": 80, "f": 96, "ff": 110, "fff": 120, "ffff": 125, "fp": 53,
}

// suddenAccents são marcas que valem só para o ponto em que aparecem.
var suddenAccents = []string{"sf", "sfz", "sffz", "fz", "rf", "rfz", "sfp", "sfpp"}

// partDynamics reconstrói a intensidade de uma parte ao longo da partitura: as marcas (p, f, ...) e
// os crescendos e diminuendos entre elas.
type partDynamics struct {
	marks   []dynamicMark
	accents []dynamicMark
	wedges  []dynamicWedge
	open    *dynamicWedge
}

type dynamicMark struct {
	measure  int
	at       float64 // no compasso; depois de resolve, desde o início da partitura
	velocity float64
}

type dynamicWedge struct {
	from, to  dynamicMark // to.velocity é calculada em resolve
	direction float64     // +1 crescendo, -1 diminuendo
}

func (d *partDynamics) read(dir *mxDirection, measure int, at float64) {
	mark := dynamicMark{measure: measure, at: at}
	sudden := false
	for _, t := range dir.Types {
		for _, name := range t.Dynamics.names() {
			if level, ok := dynamicLevels[name]; ok {
				mark.velocity = float64(level)
			} else if slices.Contains(suddenAccents, name) {
				sudden = true
			}
		}
		if t.Wedge == nil {
			continue
		}
		switch t.Wedge.Type {
		case "crescendo":
			d.open = &dynamicWedge{from: mark, direction: 1}
		case "diminuendo":
			d.open = &dynamicWedge{from: mark, direction: -1}
		case "stop":
			if d.open != nil {
				d.open.to = dynamicMark{measure: measure, at: at}
				d.wedges = append(d.wedges, *d.open)
				d.open = nil
			}
		}
	}
	if sudden {
		d.accents = append(d.accents, dynamicMark{measure: measure, at: at, velocity: 20})
		return
	}
	if dir.Sound != nil && dir.Sound.Dynamics > 0 {
		mark.velocity = dir.Sound.Dynamics * 0.9
	}
	if mark.velocity > 0 {
		d.marks = append(d.marks, mark)
	}
}

// wedgeReach é até onde, depois do fim de um crescendo, a próxima marca ainda conta como o destino
// dele, em semínimas; wedgeStep é a variação quando não há marca de destino.
const (
	wedgeReach = 2.0
	wedgeStep  = 16.0
)

// resolve troca posições por compasso por posições absolutas, dados os inícios dos compassos.
func (d *partDynamics) resolve(starts []float64) {
	abs := func(m *dynamicMark) { m.at += starts[m.measure] }
	for i := range d.marks {
		abs(&d.marks[i])
	}
	for i := range d.accents {
		abs(&d.accents[i])
	}
	slices.SortStableFunc(d.marks, func(a, b dynamicMark) int { return cmp.Compare(a.at, b.at) })

	for i := range d.wedges {
		w := &d.wedges[i]
		abs(&w.from)
		abs(&w.to)
		w.from.velocity = d.at(w.from.at)
		w.to.velocity = w.from.velocity + w.direction*wedgeStep
		next := slices.IndexFunc(d.marks, func(m dynamicMark) bool { return m.at > w.from.at+1e-6 })
		// Uma marca no sentido contrário (um "p" súbito depois de um crescendo) não é o destino.
		if next >= 0 && d.marks[next].at <= w.to.at+wedgeReach && (d.marks[next].velocity-w.from.velocity)*w.direction > 0 {
			w.to.velocity = d.marks[next].velocity
		}
		w.to.velocity = math.Max(math.Min(w.to.velocity, 120), 25)
		// O nível alcançado vale daí em diante, até a próxima marca.
		at, _ := slices.BinarySearchFunc(d.marks, w.to.at, func(m dynamicMark, t float64) int { return cmp.Compare(m.at, t) })
		d.marks = slices.Insert(d.marks, at, w.to)
	}
}

// at retorna a intensidade na posição absoluta pos.
func (d *partDynamics) at(pos float64) float64 {
	const eps = 1e-6
	velocity := float64(defaultVelocity)
	for _, m := range d.marks {
		if m.at > pos+eps {
			break
		}
		velocity = m.velocity
	}
	for _, w := range d.wedges {
		if w.to.velocity > 0 && pos >= w.from.at && pos < w.to.at {
			x := (pos - w.from.at) / (w.to.at - w.from.at)
			velocity = w.from.velocity + x*(w.to.velocity-w.from.velocity)
		}
	}
	for _, a := range d.accents {
		if math.Abs(a.at-pos) < eps {
			velocity += a.velocity
		}
	}
	return velocity
}

// ornaments são as instruções de execução que mudam como uma nota soa.
type ornaments struct {
	grace         []scoreNote
	length        float64 // fração da duração que soa (staccato); 0 = inteira
	arpeggio      bool
	kind          string // trill-mark, mordent, inverted-mordent ou turn
	tremolo       int    // traços do trêmulo
	tremoloDouble string // "start" ou "stop" no trêmulo entre duas notas
}

func readOrnaments(n *mxNote) (o ornaments, accent int) {
	for _, not := range n.Notations {
		o.arpeggio = o.arpeggio || not.Arpeggiate != nil
		for _, name := range not.Articulations.names() {
			switch name {
			case "staccato":
				o.length = 0.5
			case "staccatissimo", "spiccato":
				o.length = 0.3
			case "accent":
				accent = 14
			case "strong-accent":
				accent = 22
			}
		}
		if not.Ornaments == nil {
			continue
		}
		for _, item := range not.Ornaments.Items {
			switch item.XMLName.Local {
			case "trill-mark", "mordent", "inverted-mordent", "turn":
				o.kind = item.XMLName.Local
			case "tremolo":
				o.tremolo, _ = strconv.Atoi(strings.TrimSpace(item.Value))
				if item.Type == "start" || item.Type == "stop" {
					o.tremoloDouble = item.Type
				}
			}
		}
	}
	return o, accent
}

const (
	trillNotesPerSecond = 12.0
	graceMS             = 70.0
	arpeggioStepMS      = 35.0
)

// playOrnaments troca as notas com enfeite pelas que realmente soam. A melodia cantada fica como está,
// para a letra e a pontuação; só ganha as apojaturas, que soam por cima.
func (m *scoreMeasure) playOrnaments(melody string) {
	quartersPerMS := m.startTempo / 60000
	var out []scoreNote
	for i, n := range m.notes {
		o := n.ornaments
		n.ornaments = ornaments{}
		if n.drum > 0 && o.tremolo == 0 {
			out = append(out, n)
			continue
		}

		if k := float64(len(o.grace)); k > 0 {
			step := min(graceMS*quartersPerMS, n.dur/(2*k))
			for gi, g := range o.grace {
				g.start, g.dur = n.start+float64(gi)*step, step
				g.voice, g.part, g.program = n.voice+"/apojatura", n.part, n.program
				g.velocity = clampVelocity(float64(n.velocity) - 8)
				g.ornaments = ornaments{}
				out = append(out, g)
			}
			if n.voice != melody {
				n.start += k * step
				n.dur -= k * step
			}
		}
		if n.voice == melody {
			out = append(out, n)
			continue
		}

		if o.arpeggio {
			below := 0
			for _, other := range m.notes {
				if other.part == n.part && other.ornaments.arpeggio && math.Abs(other.start-n.start) < 1e-6 && other.midi < n.midi {
					below++
				}
			}
			delay := min(float64(below)*arpeggioStepMS*quartersPerMS, n.dur/2)
			n.start += delay
			n.dur -= delay
		}

		switch {
		case o.tremoloDouble == "start":
			// Alterna com as notas do outro lado do trêmulo, que tocam no contratempo.
			if end, ok := m.tremoloEnd(i); ok {
				out = append(out, repeatNote(n, n.start, end, 2*tremoloStep(o.tremolo, 1), tremoloStep(o.tremolo, 1))...)
				continue
			}
		case o.tremoloDouble == "stop":
			if start, ok := m.tremoloStart(i); ok {
				step := tremoloStep(o.tremolo, 1)
				out = append(out, repeatNote(n, start+step, n.start+n.dur, 2*step, step)...)
				continue
			}
		case o.tremolo > 0:
			step := tremoloStep(o.tremolo, n.dur)
			out = append(out, repeatNote(n, n.start, n.start+n.dur, step, step)...)
			continue
		case o.kind != "":
			out = append(out, m.ornamentNotes(n, o.kind, 1000/trillNotesPerSecond*quartersPerMS)...)
			continue
		}
		if o.length > 0 {
			n.dur *= o.length
		}
		out = append(out, n)
	}
	m.notes = out
}

// tremoloStep é a duração de cada repetição, em semínimas: cada traço divide por dois, a partir da
// semínima, ou da colcheia em notas mais curtas.
func tremoloStep(strokes int, dur float64) float64 {
	unit := 1.0
	if dur < 1 {
		unit = 0.5
	}
	return unit / math.Pow(2, float64(min(max(strokes, 1), 4)))
}

func repeatNote(n scoreNote, from, to, every, dur float64) []scoreNote {
	var out []scoreNote
	for at := from; at < to-1e-6; at += every {
		r := n
		r.start, r.dur = at, min(dur, to-at)
		r.tieStop = false
		out = append(out, r)
	}
	return out
}

// tremoloEnd e tremoloStart acham a outra ponta de um trêmulo entre duas notas.
func (m *scoreMeasure) tremoloEnd(i int) (float64, bool) {
	n := m.notes[i]
	for _, other := range m.notes[i+1:] {
		if other.voice == n.voice && other.ornaments.tremoloDouble == "stop" && other.start > n.start {
			return other.start + other.dur, true
		}
	}
	return 0, false
}

func (m *scoreMeasure) tremoloStart(i int) (float64, bool) {
	n := m.notes[i]
	for j := i - 1; j >= 0; j-- {
		other := m.notes[j]
		if other.voice == n.voice && other.ornaments.tremoloDouble == "start" && other.start < n.start {
			return other.start, true
		}
	}
	return 0, false
}

// ornamentNotes escreve um trinado, mordente ou grupeto nota a nota, com notas de duração step.
func (m *scoreMeasure) ornamentNotes(n scoreNote, kind string, step float64) []scoreNote {
	upper, lower := scaleStep(n.midi, m.fifths, 1), scaleStep(n.midi, m.fifths, -1)
	var sequence []int
	switch kind {
	case "trill-mark":
		for i := range int(math.Round(n.dur / step)) {
			if i%2 == 0 {
				sequence = append(sequence, n.midi)
			} else {
				sequence = append(sequence, upper)
			}
		}
	case "mordent":
		sequence = []int{n.midi, lower, n.midi}
	case "inverted-mordent":
		sequence = []int{n.midi, upper, n.midi}
	case "turn":
		sequence = []int{upper, n.midi, lower, n.midi}
	}
	if len(sequence) < 2 {
		return []scoreNote{n}
	}
	step = min(step, n.dur/float64(len(sequence)))

	out := make([]scoreNote, len(sequence))
	for i, midi := range sequence {
		o := n
		o.start, o.dur = n.start+float64(i)*step, step
		o.tieStop = false
		if midi != n.midi {
			o.midi, o.name = midi, synth.NoteName(midi)
		}
		out[i] = o
	}
	last := &out[len(out)-1]
	last.dur = n.start + n.dur - last.start // a última segura até o fim da nota escrita
	return out
}

// scaleStep retorna a nota vizinha de midi na escala da armadura, acima (+1) ou abaixo (-1).
func scaleStep(midi, fifths, direction int) int {
	tonic := ((fifths*7)%12 + 12) % 12
	for d := 1; d < 3; d++ {
		degree := (((midi+direction*d-tonic)%12 + 12) % 12)
		if slices.Contains([]int{0, 2, 4, 5, 7, 9, 11}, degree) {
			return midi + direction*d
		}
	}
	return midi + direction
}

func clampVelocity(v float64) int { return min(max(int(math.Round(v)), 15), 127) }
