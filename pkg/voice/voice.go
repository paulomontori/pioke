// Package voice transforms the singer's voice as it goes by: it levels the volume, tunes, doubles
// and adds ambience. It works sample by sample, with a delay of a few milliseconds, and knows
// nothing about the microphone or the sound output (see pkg/audio).
package voice

import (
	"math"
	"sync/atomic"
)

// Effect is the chosen effect.
type Effect string

const (
	Off      Effect = "off"
	Reverb   Effect = "reverb"   // room ambience
	Chorus   Effect = "chorus"   // doubled voice
	Tuned    Effect = "tuned"    // pulls to the right note without drawing attention
	Autotune Effect = "autotune" // sticks to the note, with the well-known robotic sound
)

// Effects are the effects, in the order the screens go through them.
var Effects = []Effect{Off, Reverb, Chorus, Tuned, Autotune}

// ParseEffect returns the effect with that name; ok is false if it does not exist.
func ParseEffect(name string) (e Effect, ok bool) {
	for _, e := range Effects {
		if string(e) == name {
			return e, true
		}
	}
	return Off, false
}

type recipe struct {
	reverb, chorus float64
	tune           bool
	glideMS        float64 // how long the voice takes to reach the note
	reach          float64 // up to how many semitones the voice is pulled to the melody
}

var recipes = map[Effect]recipe{
	Off:      {},
	Reverb:   {reverb: 0.34},
	Chorus:   {reverb: 0.18, chorus: 0.42},
	Tuned:    {reverb: 0.28, chorus: 0.12, tune: true, glideMS: 45, reach: 4},
	Autotune: {reverb: 0.22, tune: true, glideMS: 6, reach: 6},
}

// Target is where the tuning takes the voice.
type Target struct {
	Notes []int    // notes of the melody at this moment (MIDI, in any octave)
	Scale [12]bool // notes of the song, for when the melody does not help; all false = any semitone
}

// Controls are the settings of a Processor, which can change at any moment, from any goroutine.
type Controls struct {
	effect atomic.Pointer[recipe]
	volume atomic.Uint64 // float64
	target atomic.Pointer[Target]
}

// NewControls starts without an effect, at normal volume.
func NewControls() *Controls {
	c := &Controls{}
	c.SetEffect(Off)
	c.SetVolume(1)
	c.SetTarget(Target{})
	return c
}

func (c *Controls) SetEffect(e Effect) {
	r := recipes[e]
	c.effect.Store(&r)
}

// SetVolume changes the voice volume; 1 is normal.
func (c *Controls) SetVolume(v float64) { c.volume.Store(math.Float64bits(v)) }

func (c *Controls) SetTarget(t Target) { c.target.Store(&t) }

// Processor applies the effects. Process must be called from a single goroutine.
type Processor struct {
	*Controls

	lowCut, nasal, air biquad
	level              leveler
	pitch              *pitchTracker
	shift              *shifter
	chorus             *chorus
	reverb             *reverb
	limiter            limiter

	since          int     // samples since the last pitch measurement
	cents          float64 // correction in use
	wantCents      float64
	lastNote       float64 // last note chosen, so as not to swing between two
	glideMS        float64
	glide          float64
	rate           float64
	gain           float64 // smoothed volume
	wetTune        float64 // how much of the voice goes through the pitch correction
	wetRev, wetCho float64
}

func NewProcessor(sampleRate int, controls *Controls) *Processor {
	rate := float64(sampleRate)
	return &Processor{
		Controls: controls,
		rate:     rate,
		lowCut:   highPass(rate, 70),
		nasal:    peak(rate, 1100, 0.8, -2),
		air:      highShelf(rate, 7000, 1),
		level:    newLeveler(rate),
		pitch:    newPitchTracker(rate),
		shift:    newShifter(rate),
		chorus:   newChorus(rate),
		reverb:   newReverb(rate),
		limiter:  newLimiter(rate),
		lastNote: math.NaN(),
	}
}

// Process reads the voice from in and writes to out the stereo sound, interleaved, twice as long.
func (p *Processor) Process(in, out []float32) {
	fx, target := p.effect.Load(), p.target.Load()
	volume := math.Float64frombits(p.volume.Load())
	if fx.glideMS != p.glideMS {
		p.glideMS = fx.glideMS
		p.glide = 1 - math.Exp(-1000/(max(fx.glideMS, 1)*p.rate))
	}
	const smooth = 0.0005 // so that volume and effect changes do not click
	for i, s := range in {
		x := float64(s)
		if x != x || math.IsInf(x, 0) {
			x = 0
		}
		x = p.level.next(p.lowCut.next(x))
		p.pitch.write(x)
		if p.since++; p.since >= pitchEvery {
			p.since = 0
			p.retune(fx, target)
		}
		p.cents += (p.wantCents - p.cents) * p.glide
		tuned := p.shift.next(x, math.Exp2(p.cents/1200), p.pitch.period)
		want := 0.0
		if fx.tune {
			want = 1
		}
		p.wetTune += (want - p.wetTune) * smooth
		x = p.air.next(p.nasal.next(x + p.wetTune*(tuned-x)))

		p.gain += (volume - p.gain) * smooth
		p.wetRev += (fx.reverb - p.wetRev) * smooth
		p.wetCho += (fx.chorus - p.wetCho) * smooth
		chL, chR := p.chorus.next(x)
		l, r := x+p.wetCho*chL, x+p.wetCho*chR
		revL, revR := p.reverb.next((l + r) / 2)
		l, r = p.gain*(l+p.wetRev*revL), p.gain*(r+p.wetRev*revR)
		g := p.limiter.next(l, r)
		out[2*i], out[2*i+1] = float32(limit(g*l)), float32(limit(g*r))
	}
}

// pitchEvery is every how many samples the pitch is measured (about 5 ms).
const pitchEvery = 256

func (p *Processor) retune(fx *recipe, target *Target) {
	voiced := p.pitch.detect()
	if !fx.tune {
		p.wantCents, p.lastNote = 0, math.NaN()
		return
	}
	if !voiced {
		if p.pitch.silent > 3 { // consonant: goes through as it came
			p.wantCents = 0
		}
		return
	}
	sung := 69 + 12*math.Log2(p.rate/p.pitch.period/440)
	p.lastNote = nearestNote(sung, p.lastNote, fx.reach, target)
	p.wantCents = 100 * (p.lastNote - sung)
}

// nearestNote picks the note to take the voice to, which is at sung: the melody's nearest one, in
// any octave, if it is within reach, or the nearest one in the scale. Between two at almost the
// same distance, it stays with last.
func nearestNote(sung, last, reach float64, t *Target) float64 {
	best, dist := math.NaN(), math.Inf(1)
	consider := func(note float64) {
		d := math.Abs(note - sung)
		if note == last {
			d -= 0.3
		}
		if d < dist {
			best, dist = note, d
		}
	}
	for _, key := range t.Notes {
		note := float64(key) + 12*math.Round((sung-float64(key))/12)
		for _, n := range []float64{note - 12, note, note + 12} {
			if math.Abs(n-sung) <= reach {
				consider(n)
			}
		}
	}
	if !math.IsNaN(best) {
		return best
	}
	any := t.Scale == [12]bool{}
	for n := math.Floor(sung) - 3; n <= sung+4; n++ {
		if any || t.Scale[((int(n)%12)+12)%12] {
			consider(n)
		}
	}
	return best
}

// limit rounds the peaks too short for the limiter.
func limit(x float64) float64 {
	const knee = 0.88
	a := math.Abs(x)
	if a <= knee {
		return x
	}
	return math.Copysign(knee+(1-knee)*math.Tanh((a-knee)/(1-knee)), x)
}
