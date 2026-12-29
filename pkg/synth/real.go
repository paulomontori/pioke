package synth

import (
	"cmp"
	"math"
	"slices"

	"github.com/sinshu/go-meltysynth/meltysynth"

	"pioke/pkg/i18n"
	"pioke/pkg/model"
	"pioke/pkg/soundfont"
)

const (
	// guideProgram is the instrument of the guide melody when there are lyrics: the clarinet has a
	// clear attack and a steady sound, easy to follow, and is not mistaken for the singer's voice.
	guideProgram = 72
	// chordProgram plays the chords of events without a melody.
	chordProgram = 25

	guideVelocity = 100

	melodyVolume        = 112 // volume of the melody channel, 0 to 127
	accompanimentVolume = 78
	backingVolume       = 105
	// drumGain raises the volume of the drums relative to the rest of the accompaniment: the hits
	// are short and would get lost behind the sustained notes.
	drumGain = 1.4

	drumChannel = 9
	// tailMS is how long the sound still rings after the last note.
	tailMS = 450
	// realPeak is the peak of the final audio: a little below the maximum, so as not to distort in
	// the speakers.
	realPeak = 0.85
)

// realNote is a note with an absolute time, ready to go to the synthesizer.
type realNote struct {
	startMS, endMS int64
	key, velocity  int
	program        int // 1 to 128
	drum, melody   bool
	mixer          int // index in mixers; 0 = no controls of its own
}

// mixer is the controls that a group of tracks follows during the song.
type mixer struct {
	drums    bool
	program  int
	controls []model.Control
}

// realPlan is what the real timbre is going to play.
type realPlan struct {
	font     *meltysynth.SoundFont
	complete bool // the SoundFont has every instrument

	notes     []realNote
	mixers    []mixer
	guideGain float64
	volume    int   // of the accompaniment, 0 to 127
	endMS     int64 // where the song ends, not counting the ringing
}

// planReal prepares the song to be played with samples of recorded instruments, each part with the
// instrument the score asks for. guideGain is the volume of the guide melody, from 0 (no guide) to
// 1.
func planReal(s *model.Karaoke, guideGain float64) (*realPlan, error) {
	font, complete, err := soundfont.Font()
	if err != nil {
		return nil, err
	}
	p := &realPlan{font: font, complete: complete, mixers: mixersOf(s), guideGain: guideGain, volume: accompanimentVolume, endMS: s.DurationMS}
	if guideGain > 0 {
		p.notes = melodyNotes(s)
	}
	p.notes = append(p.notes, accompanimentNotes(s)...)
	if guideGain == 0 {
		p.volume = backingVolume
		if len(p.notes) == 0 {
			p.notes = segmentNotes(chordSegments(s.Chords), chordProgram)
		}
	}
	for _, n := range p.notes {
		p.endMS = max(p.endMS, n.endMS)
	}
	return p, nil
}

// realRenderer generates the sound of a plan little by little.
type realRenderer struct {
	bank   *synthBank
	events []synthEvent
	pos    int // samples already generated
}

func (p *realPlan) renderer() (*realRenderer, error) {
	bank := &synthBank{font: p.font, complete: p.complete, guideGain: p.guideGain, volume: p.volume, channels: map[voice]bankChannel{}}
	events := bank.schedule(p.notes, p.mixers)
	if bank.err != nil {
		return nil, i18n.Errorf("error preparing the synthesizer: %w", bank.err)
	}
	return &realRenderer{bank: bank, events: events}, nil
}

// next fills left and right with the next samples.
func (r *realRenderer) next(left, right []float32) {
	done := 0
	for done < len(left) {
		n := len(left) - done
		if len(r.events) > 0 {
			at := sampleAt(r.events[0].ms) - r.pos
			if at <= 0 {
				r.events[0].play()
				r.events = r.events[1:]
				continue
			}
			n = min(n, at)
		}
		r.bank.render(left[done:done+n], right[done:done+n])
		done += n
		r.pos += n
	}
}

type synthEvent struct {
	ms    int64
	order int // at the same moment: release, adjust and only then play, so that repeated notes sound separate
	play  func()
}

const (
	orderRelease = iota
	orderControl
	orderPlay
)

// voice is what shares a channel: the same instrument, with the same controls.
type voice struct {
	program      int
	melody, drum bool
	mixer        int
}

type bankChannel struct {
	syn     *meltysynth.Synthesizer
	channel int32
}

// synthBank plays as many channels as the song needs: each synthesizer has only 16, one of them for
// percussion, and another one is opened when they run out.
type synthBank struct {
	font      *meltysynth.SoundFont
	complete  bool // the SoundFont has every instrument
	guideGain float64
	volume    int // of the accompaniment, 0 to 127

	synths         []*meltysynth.Synthesizer
	melodic, drums int // channels of each type already used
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

// open reserves a channel and prepares it for v.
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

// baseVolume is the channel volume, from 0 to 127, for a track at the default volume.
func (b *synthBank) baseVolume(v voice) float64 {
	switch {
	case v.melody:
		// The channel volume acts squared on the amplitude.
		return math.Round(melodyVolume * math.Sqrt(b.guideGain))
	case v.drum:
		return math.Floor(float64(b.volume) * drumGain)
	}
	return float64(b.volume)
}

// defaultTrackVolume is the volume of a track that does not give its own, on the MIDI scale.
const defaultTrackVolume = 100

// control applies a control. The track volume is relative to base, so that the balance with the
// guide melody is the same in any song format.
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

// schedule spreads the notes over the channels and turns them into an ordered list of events.
func (b *synthBank) schedule(notes []realNote, mixers []mixer) []synthEvent {
	// Two voices can play the same key of the same instrument at the same time; the key is only
	// released when the last of them ends.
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

// mixersOf groups the tracks by the controls they follow. The first group is that of the ones
// without any.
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

// melodyNotes converts the melody, with the same times used by the other timbres. In a song without
// lyrics it plays with the instrument of the score.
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

// segmentNotes converts segments into notes; those with more than one frequency are chords, played
// on the guitar.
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
