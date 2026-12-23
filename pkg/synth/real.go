package synth

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/sinshu/go-meltysynth/meltysynth"

	"pioke/pkg/songfile"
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
}

// renderReal sintetiza a música com amostras de instrumentos gravados, cada parte com o instrumento
// que a partitura pede. Sem guide, a melodia não toca.
func renderReal(s *songfile.Song, guide bool) ([]byte, error) {
	if guide {
		return renderRealMix(s, 1)
	}
	return renderRealMix(s, 0)
}

// renderRealMix é renderReal com o volume da melodia guia, de 0 (sem guia) a 1.
func renderRealMix(s *songfile.Song, guideGain float64) ([]byte, error) {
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
			notes = segmentNotes(buildChordSegments(s), chordProgram)
		}
	}

	settings := meltysynth.NewSynthesizerSettings(SampleRate)
	settings.MaximumPolyphony = 160
	syn, err := meltysynth.NewSynthesizer(font, settings)
	if err != nil {
		return nil, fmt.Errorf("erro ao preparar o sintetizador: %w", err)
	}

	end := s.TotalDurationMS()
	for _, n := range notes {
		end = max(end, n.endMS)
	}
	left := make([]float32, sampleAt(end+tailMS))
	right := make([]float32, len(left))
	pos := 0
	for _, e := range scheduleEvents(syn, notes, guideGain, volume, complete) {
		if at := min(sampleAt(e.ms), len(left)); at > pos {
			syn.Render(left[pos:at], right[pos:at])
			pos = at
		}
		e.play()
	}
	syn.Render(left[pos:], right[pos:])
	return stereoPCM(left, right), nil
}

type synthEvent struct {
	ms   int64
	off  bool
	play func()
}

// scheduleEvents distribui as notas pelos canais e as transforma em uma lista de eventos em ordem.
func scheduleEvents(syn *meltysynth.Synthesizer, notes []realNote, guideGain float64, accompanimentVolume int, complete bool) []synthEvent {
	type voice struct {
		program int
		melody  bool
	}
	channels := map[voice]int32{}
	next := int32(0)
	channelOf := func(n realNote) int32 {
		if n.drum {
			return drumChannel
		}
		v := voice{n.program, n.melody}
		if ch, ok := channels[v]; ok {
			return ch
		}
		ch := next
		if ch > 15 { // mais de 15 instrumentos: os últimos dividem um canal
			ch = 15
		} else if next++; next == drumChannel {
			next++
		}
		channels[v] = ch

		program := n.program - 1
		if !complete {
			program = soundfont.Closest(program)
		}
		volume := accompanimentVolume
		if n.melody {
			// O volume do canal age ao quadrado sobre a amplitude.
			volume = int(math.Round(melodyVolume * math.Sqrt(guideGain)))
		}
		const programChange, controlChange, volumeController = 0xC0, 0xB0, 7
		syn.ProcessMidiMessage(ch, programChange, int32(program), 0)
		syn.ProcessMidiMessage(ch, controlChange, volumeController, int32(volume))
		return ch
	}
	syn.ProcessMidiMessage(drumChannel, 0xB0, 7, min(int32(float64(accompanimentVolume)*drumGain), 127))

	// Duas vozes podem tocar a mesma tecla do mesmo instrumento ao mesmo tempo; a tecla só é solta
	// quando a última delas termina.
	type key struct{ channel, key int32 }
	held := map[key]int{}

	events := make([]synthEvent, 0, 2*len(notes))
	for _, n := range notes {
		if n.drum && !complete {
			n.key = soundfont.ClosestDrum(n.key)
		}
		k := key{channelOf(n), int32(n.key)}
		velocity := int32(n.velocity)
		events = append(events,
			synthEvent{ms: n.startMS, play: func() {
				if held[k] > 0 && k.channel != drumChannel {
					syn.NoteOff(k.channel, k.key)
				}
				held[k]++
				syn.NoteOn(k.channel, k.key, velocity)
			}},
			synthEvent{ms: n.endMS, off: true, play: func() {
				if held[k]--; held[k] == 0 {
					syn.NoteOff(k.channel, k.key)
				}
			}})
	}
	slices.SortStableFunc(events, func(a, b synthEvent) int {
		if c := cmp.Compare(a.ms, b.ms); c != 0 {
			return c
		}
		switch { // no mesmo instante, solta antes de tocar, para notas repetidas soarem separadas
		case a.off && !b.off:
			return -1
		case b.off && !a.off:
			return 1
		}
		return 0
	})
	return events
}

// melodyNotes converte a melodia, com os mesmos tempos usados pelos outros timbres. Numa música sem
// letra ela toca com o instrumento da partitura.
func melodyNotes(s *songfile.Song) []realNote {
	program := guideProgram
	hasLyrics := false
	written := 0
	for _, ev := range s.Timeline {
		hasLyrics = hasLyrics || ev.Lyric != ""
		for _, syl := range ev.Syllables {
			hasLyrics = hasLyrics || syl.Text != ""
			if written == 0 {
				written = syl.Program
			}
		}
	}
	if !hasLyrics && written > 0 {
		program = written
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

func accompanimentNotes(s *songfile.Song) []realNote {
	var notes []realNote
	for i := range s.Timeline {
		ev := &s.Timeline[i]
		for _, a := range ev.Accompaniment {
			if a.DurationMS <= 0 {
				continue
			}
			start := ev.TimeMS + a.OffsetMS
			n := realNote{startMS: start, endMS: start + a.DurationMS, key: a.Drum, drum: a.Drum > 0, velocity: a.Velocity, program: a.Program}
			if !n.drum {
				freq, ok := NoteNameToFrequency(a.Pitch)
				if !ok {
					continue
				}
				n.key = FrequencyToNote(freq)
			}
			if n.velocity <= 0 {
				n.velocity = 80
			}
			if n.program <= 0 {
				n.program = 1
			}
			if n.key < 0 || n.key > 127 {
				continue
			}
			notes = append(notes, n)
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
