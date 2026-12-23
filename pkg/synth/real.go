package synth

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/sinshu/go-meltysynth/meltysynth"

	"pioke/pkg/model"
	"pioke/pkg/soundfont"
)

const (
	// guideProgram é o instrumento da melodia guia quando há letra: o clarinete tem ataque claro e som
	// estável, fácil de seguir, e não se confunde com a voz de quem canta.
	guideProgram = 72
	// chordProgram toca os acordes de eventos sem melodia.
	chordProgram = 25

	guideVelocity = 100

	melodyVolume        = 112 // volume do canal da melodia, 0 a 127
	accompanimentVolume = 78
	backingVolume       = 105
	// drumGain aumenta o volume da bateria em relação ao resto do acompanhamento: as batidas são curtas e
	// sumiriam atrás das notas sustentadas.
	drumGain = 1.4

	drumChannel = 9
	// tailMS é quanto o som ainda ressoa depois da última nota.
	tailMS = 450
	// realPeak é o pico do áudio final: um pouco abaixo do máximo, para não distorcer na caixa.
	realPeak = 0.85
)

// realNote é uma nota com tempo absoluto, pronta para ir ao sintetizador.
type realNote struct {
	startMS, endMS int64
	key, velocity  int
	program        int // 1 a 128
	drum, melody   bool
	mixer          int // índice em mixers; 0 = sem controles próprios
}

// mixer são os controles que um grupo de faixas segue durante a música.
type mixer struct {
	drums    bool
	program  int
	controls []model.Control
}

// renderReal sintetiza a música com amostras de instrumentos gravados, cada parte com o instrumento
// que a partitura pede. Sem guide, a melodia não toca.
func renderReal(s *model.Karaoke, guide bool) ([]byte, error) {
	if guide {
		return renderRealMix(s, 1)
	}
	return renderRealMix(s, 0)
}

// renderRealMix é renderReal com o volume da melodia guia, de 0 (sem guia) a 1.
func renderRealMix(s *model.Karaoke, guideGain float64) ([]byte, error) {
	guide := guideGain > 0
	font, complete, err := soundfont.Font()
	if err != nil {
		return nil, err
	}

	var notes []realNote
	if guide {
		notes = melodyNotes(s)
	}
	notes = append(notes, accompanimentNotes(s)...)
	volume := accompanimentVolume
	if !guide {
		volume = backingVolume
		if len(notes) == 0 {
			notes = segmentNotes(chordSegments(s.Chords), chordProgram)
		}
	}

	end := s.DurationMS
	for _, n := range notes {
		end = max(end, n.endMS)
	}
	bank := &synthBank{font: font, complete: complete, guideGain: guideGain, volume: volume, channels: map[voice]bankChannel{}}
	events := bank.schedule(notes, mixersOf(s))
	if bank.err != nil {
		return nil, fmt.Errorf("erro ao preparar o sintetizador: %w", bank.err)
	}

	left := make([]float32, sampleAt(end+tailMS))
	right := make([]float32, len(left))
	pos := 0
	for _, e := range events {
		if at := min(sampleAt(e.ms), len(left)); at > pos {
			bank.render(left[pos:at], right[pos:at])
			pos = at
		}
		e.play()
	}
	bank.render(left[pos:], right[pos:])
	return stereoPCM(left, right), nil
}

type synthEvent struct {
	ms    int64
	order int // no mesmo instante: solta, ajusta e só então toca, para notas repetidas soarem separadas
	play  func()
}

const (
	orderRelease = iota
	orderControl
	orderPlay
)

// voice é quem divide um canal: o mesmo instrumento, com os mesmos controles.
type voice struct {
	program      int
	melody, drum bool
	mixer        int
}

type bankChannel struct {
	syn     *meltysynth.Synthesizer
	channel int32
}

// synthBank toca quantos canais a música precisar: cada sintetizador tem só 16, um deles para percussão, e
// abre-se outro quando eles acabam.
type synthBank struct {
	font      *meltysynth.SoundFont
	complete  bool // o SoundFont tem todos os instrumentos
	guideGain float64
	volume    int // do acompanhamento, 0 a 127

	synths         []*meltysynth.Synthesizer
	melodic, drums int // canais já usados de cada tipo
	channels       map[voice]bankChannel
	mixL, mixR     []float32
	err            error
}

func (b *synthBank) synth(i int) *meltysynth.Synthesizer {
	for len(b.synths) <= i {
		settings := meltysynth.NewSynthesizerSettings(SampleRate)
		settings.MaximumPolyphony = 160
		syn, err := meltysynth.NewSynthesizer(b.font, settings)
		if err != nil {
			b.err = err
			return nil
		}
		b.synths = append(b.synths, syn)
	}
	return b.synths[i]
}

func (b *synthBank) render(left, right []float32) {
	for i, syn := range b.synths {
		if i == 0 {
			syn.Render(left, right)
			continue
		}
		if len(b.mixL) < len(left) {
			b.mixL, b.mixR = make([]float32, len(left)), make([]float32, len(left))
		}
		l, r := b.mixL[:len(left)], b.mixR[:len(left)]
		syn.Render(l, r)
		for j := range l {
			left[j] += l[j]
			right[j] += r[j]
		}
	}
}

// open reserva um canal e o prepara para v.
func (b *synthBank) open(v voice) bankChannel {
	const melodicChannels = 15
	var c bankChannel
	if v.drum {
		c = bankChannel{b.synth(b.drums), drumChannel}
		b.drums++
	} else {
		n := int32(b.melodic % melodicChannels)
		if n >= drumChannel {
			n++
		}
		c = bankChannel{b.synth(b.melodic / melodicChannels), n}
		b.melodic++
	}
	if b.err != nil {
		return c
	}
	if !v.drum {
		b.control(c, model.Control{Kind: model.ProgramChange, Value: v.program}, 0)
	}
	b.control(c, model.Control{Kind: model.Volume, Value: defaultTrackVolume}, b.baseVolume(v))
	return c
}

// baseVolume é o volume do canal, de 0 a 127, para uma faixa no volume padrão.
func (b *synthBank) baseVolume(v voice) float64 {
	switch {
	case v.melody:
		// O volume do canal age ao quadrado sobre a amplitude.
		return math.Round(melodyVolume * math.Sqrt(b.guideGain))
	case v.drum:
		return math.Floor(float64(b.volume) * drumGain)
	}
	return float64(b.volume)
}

// defaultTrackVolume é o volume de uma faixa que não informa o seu, na escala do MIDI.
const defaultTrackVolume = 100

// control aplica um controle. O volume da faixa é relativo a base, para o equilíbrio com a melodia guia ser o
// mesmo em qualquer formato de música.
func (b *synthBank) control(c bankChannel, ctl model.Control, base float64) {
	const controlChange, programChange, pitchBend = 0xB0, 0xC0, 0xE0
	send := func(controller, value int) {
		c.syn.ProcessMidiMessage(c.channel, controlChange, int32(controller), int32(min(max(value, 0), 127)))
	}
	switch ctl.Kind {
	case model.ProgramChange:
		program := ctl.Value - 1
		if !b.complete {
			program = soundfont.Closest(program)
		}
		c.syn.ProcessMidiMessage(c.channel, programChange, int32(program), 0)
	case model.Volume:
		send(7, int(base*float64(ctl.Value)/defaultTrackVolume))
	case model.Pan:
		send(10, ctl.Value)
	case model.Expression:
		send(11, ctl.Value)
	case model.Sustain:
		send(64, ctl.Value)
	case model.BendRange:
		send(101, 0)
		send(100, 0)
		send(6, ctl.Value)
	case model.PitchBend:
		v := int32(min(max(ctl.Value+8192, 0), 16383))
		c.syn.ProcessMidiMessage(c.channel, pitchBend, v&0x7F, v>>7)
	}
}

// schedule distribui as notas pelos canais e as transforma em uma lista de eventos em ordem.
func (b *synthBank) schedule(notes []realNote, mixers []mixer) []synthEvent {
	// Duas vozes podem tocar a mesma tecla do mesmo instrumento ao mesmo tempo; a tecla só é solta
	// quando a última delas termina.
	type key struct {
		bankChannel
		key int32
	}
	held := map[key]int{}

	events := make([]synthEvent, 0, 2*len(notes))
	for _, n := range notes {
		v := voice{n.program, n.melody, n.drum, n.mixer}
		if n.drum {
			v.program = 0
			if !b.complete {
				n.key = soundfont.ClosestDrum(n.key)
			}
		}
		c, ok := b.channels[v]
		if !ok {
			if c = b.open(v); b.err != nil {
				return nil
			}
			b.channels[v] = c
			for _, ctl := range mixers[n.mixer].controls {
				base := b.baseVolume(v)
				events = append(events, synthEvent{ctl.StartMS, orderControl, func() { b.control(c, ctl, base) }})
			}
		}
		k := key{c, int32(n.key)}
		velocity := int32(n.velocity)
		events = append(events,
			synthEvent{n.startMS, orderPlay, func() {
				if held[k] > 0 && !n.drum {
					c.syn.NoteOff(c.channel, k.key)
				}
				held[k]++
				c.syn.NoteOn(c.channel, k.key, velocity)
			}},
			synthEvent{n.endMS, orderRelease, func() {
				if held[k]--; held[k] == 0 {
					c.syn.NoteOff(c.channel, k.key)
				}
			}})
	}
	slices.SortStableFunc(events, func(a, b synthEvent) int {
		return cmp.Or(cmp.Compare(a.ms, b.ms), cmp.Compare(a.order, b.order))
	})
	return events
}

// mixersOf agrupa as faixas pelos controles que seguem. O primeiro grupo é o das que não têm nenhum.
func mixersOf(s *model.Karaoke) []mixer {
	mixers := []mixer{{}}
	for _, t := range s.Tracks {
		if len(t.Controls) > 0 && mixerIndex(mixers, t) < 0 {
			mixers = append(mixers, mixer{t.Drums, t.Program, t.Controls})
		}
	}
	return mixers
}

func mixerIndex(mixers []mixer, t model.Track) int {
	if len(t.Controls) == 0 {
		return 0
	}
	return slices.IndexFunc(mixers, func(m mixer) bool {
		return m.drums == t.Drums && m.program == t.Program && slices.Equal(m.controls, t.Controls)
	})
}

// melodyNotes converte a melodia, com os mesmos tempos usados pelos outros timbres. Numa música sem
// letra ela toca com o instrumento da partitura.
func melodyNotes(s *model.Karaoke) []realNote {
	program := guideProgram
	if len(s.Lyrics) == 0 && s.MelodyProgram > 0 {
		program = s.MelodyProgram
	}
	notes := segmentNotes(BuildSegments(s), program)
	for i := range notes {
		notes[i].melody = true
		notes[i].velocity = guideVelocity
	}
	return notes
}

// segmentNotes converte segmentos em notas; os que têm mais de uma frequência são acordes, tocados
// ao violão.
func segmentNotes(segments []Segment, program int) []realNote {
	var notes []realNote
	var cursorMS int64
	for _, seg := range segments {
		p := program
		if len(seg.Freqs) > 1 {
			p = chordProgram
		}
		for _, f := range seg.Freqs {
			notes = append(notes, realNote{startMS: cursorMS, endMS: cursorMS + seg.DurationMS, key: FrequencyToNote(f), velocity: 80, program: p})
		}
		cursorMS += seg.DurationMS
	}
	return notes
}

func accompanimentNotes(s *model.Karaoke) []realNote {
	var notes []realNote
	mixers := mixersOf(s)
	for _, t := range s.Tracks {
		group := mixerIndex(mixers, t)
		for _, n := range t.Notes {
			notes = append(notes, realNote{startMS: n.StartMS, endMS: n.EndMS(), key: n.Key, velocity: n.Velocity, program: t.Program, drum: t.Drums, mixer: group})
		}
	}
	return notes
}

// stereoPCM converte o áudio em PCM estéreo 16-bit, ajustando o volume para o pico ficar em realPeak
// e apagando o fim aos poucos.
func stereoPCM(left, right []float32) []byte {
	fade := min(sampleAt(tailMS/2), len(left))
	for i := range fade {
		g := float32(i) / float32(fade)
		left[len(left)-1-i] *= g
		right[len(right)-1-i] *= g
	}
	var peak float32
	for i := range left {
		peak = max(peak, left[i], -left[i], right[i], -right[i])
	}
	gain := float32(0)
	if peak > 0 {
		gain = realPeak * math.MaxInt16 / peak
	}
	out := make([]byte, len(left)*BytesPerSample*ChannelCount)
	for i := range left {
		putSample(out[4*i:], left[i]*gain)
		putSample(out[4*i+2:], right[i]*gain)
	}
	return out
}
