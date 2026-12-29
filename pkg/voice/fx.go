package voice

import "math"

// biquad is a second-order filter.
type biquad struct{ b0, b1, b2, a1, a2, z1, z2 float64 }

func (f *biquad) next(x float64) float64 {
	y := f.b0*x + f.z1
	f.z1 = f.b1*x - f.a1*y + f.z2 + 1e-20 // the rest avoids tiny numbers, which are slow
	f.z2 = f.b2*x - f.a2*y
	return y
}

func highPass(rate, hz float64) biquad {
	sin, cos := math.Sincos(2 * math.Pi * hz / rate)
	alpha := sin / math.Sqrt2
	a0 := 1 + alpha
	return biquad{b0: (1 + cos) / 2 / a0, b1: -(1 + cos) / a0, b2: (1 + cos) / 2 / a0, a1: -2 * cos / a0, a2: (1 - alpha) / a0}
}

// peak boosts or cuts, in db, the frequencies around hz.
func peak(rate, hz, q, db float64) biquad {
	a := math.Pow(10, db/40)
	sin, cos := math.Sincos(2 * math.Pi * hz / rate)
	alpha := sin / (2 * q)
	a0 := 1 + alpha/a
	return biquad{b0: (1 + alpha*a) / a0, b1: -2 * cos / a0, b2: (1 - alpha*a) / a0, a1: -2 * cos / a0, a2: (1 - alpha/a) / a0}
}

func highShelf(rate, hz, db float64) biquad {
	a := math.Pow(10, db/40)
	sin, cos := math.Sincos(2 * math.Pi * hz / rate)
	k := 2 * math.Sqrt(a) * sin / math.Sqrt2
	a0 := (a + 1) - (a-1)*cos + k
	return biquad{
		b0: a * ((a + 1) + (a-1)*cos + k) / a0,
		b1: -2 * a * ((a - 1) + (a+1)*cos) / a0,
		b2: a * ((a + 1) + (a-1)*cos - k) / a0,
		a1: 2 * ((a - 1) - (a+1)*cos) / a0,
		a2: ((a + 1) - (a-1)*cos - k) / a0,
	}
}

// leveler keeps the voice volume similar between those who sing loudly and softly, and silences an
// idle microphone.
type leveler struct {
	attack, release float64
	slow            float64 // of the gain: slowly, to follow the person and not each syllable, which would bring out the "s" sounds
	env             float64 // recent volume
	hold, holdLen   int
	gate, gain      float64
}

const (
	targetLevel = 0.16  // -16 dB
	gateOpen    = 0.006 // -44 dB; below half of that, after a while, silence
	maxBoost    = 2.5   // +8 dB: more than that brings feedback
	minBoost    = 0.35
)

func newLeveler(rate float64) leveler {
	per := func(ms float64) float64 { return 1 - math.Exp(-1000/(ms*rate)) }
	return leveler{attack: per(5), release: per(250), slow: per(400), holdLen: int(rate * 0.25), gain: 1}
}

func (l *leveler) next(x float64) float64 {
	a := math.Abs(x)
	if a > l.env {
		l.env += (a - l.env) * l.attack
	} else {
		l.env += (a - l.env) * l.release
	}
	switch {
	case l.env > gateOpen:
		l.hold = l.holdLen
	case l.env < gateOpen/2 && l.hold > 0:
		l.hold--
	}
	open := 0.0
	if l.hold > 0 {
		open = 1
		// Half of the difference: the person can still sing louder or softer.
		want := min(max(math.Sqrt(targetLevel/max(l.env, 1e-4)), minBoost), maxBoost)
		l.gain += (want - l.gain) * l.slow
	}
	rate := l.release
	if open > l.gate {
		rate = l.attack
	}
	l.gate += (open - l.gate) * rate
	return x * l.gain * l.gate
}

// chorus adds two copies of the voice with a swaying delay, one on each side.
type chorus struct {
	buf    []float64
	pos    int
	phase  [2]float64
	step   [2]float64
	depth  float64
	center [2]float64
	tone   biquad
}

func newChorus(rate float64) *chorus {
	return &chorus{
		tone:   highPass(rate, 250), // without low frequencies, which would cancel out with those of the voice
		buf:    make([]float64, 1<<13),
		step:   [2]float64{2 * math.Pi * 0.7 / rate, 2 * math.Pi * 1.1 / rate},
		phase:  [2]float64{0, 2},
		depth:  0.0018 * rate,
		center: [2]float64{0.021 * rate, 0.029 * rate},
	}
}

func (c *chorus) next(x float64) (l, r float64) {
	mask := len(c.buf) - 1
	c.buf[c.pos&mask] = c.tone.next(x)
	c.pos++
	var out [2]float64
	for i := range out {
		if c.phase[i] += c.step[i]; c.phase[i] > 2*math.Pi {
			c.phase[i] -= 2 * math.Pi
		}
		out[i] = hermite(c.buf, mask, float64(c.pos-1)-c.center[i]-c.depth*math.Sin(c.phase[i]))
	}
	return out[0], out[1]
}

// reverb is a room: a few all-pass filters spread the sound, and eight delays that feed one another make
// the tail. The delays sway slightly, so that the room has no note of its own, which would sound metallic.
type reverb struct {
	pre             delayLine
	preDelay        float64
	lowCut, highCut biquad
	spread          [4]allpass
	lines           [8]delayLine
	length          [8]float64
	feedback        [8]float64
	damp            [8]float64
	phase, step     float64
}

type delayLine struct {
	buf []float64
	pos int
}

func newDelayLine(size int) delayLine {
	n := 1
	for n < size+4 {
		n *= 2
	}
	return delayLine{buf: make([]float64, n)}
}

func (d *delayLine) write(x float64) {
	d.buf[d.pos&(len(d.buf)-1)] = x
	d.pos++
}

// read returns what was written delay samples ago.
func (d *delayLine) read(delay float64) float64 {
	return hermite(d.buf, len(d.buf)-1, float64(d.pos-1)-delay)
}

type allpass struct {
	buf []float64
	pos int
}

func (a *allpass) next(x float64) float64 {
	const g = 0.6
	y := a.buf[a.pos]
	v := x - g*y
	a.buf[a.pos] = v
	if a.pos++; a.pos == len(a.buf) {
		a.pos = 0
	}
	return y + g*v
}

func newReverb(rate float64) *reverb {
	const (
		preMS   = 25
		decayMS = 1500 // until it falls by 60 dB
	)
	r := &reverb{
		pre: newDelayLine(int(preMS*rate/1000) + 1), preDelay: preMS * rate / 1000,
		lowCut: highPass(rate, 250), highCut: highShelf(rate, 5000, -9),
		step: 2 * math.Pi * 0.6 / rate,
	}
	for i, ms := range []float64{4.77, 3.59, 12.73, 9.31} {
		r.spread[i].buf = make([]float64, int(ms*rate/1000))
	}
	for i, ms := range []float64{31.7, 37.1, 41.3, 47.9, 53.3, 59.9, 67.1, 73.7} {
		r.length[i] = ms * rate / 1000
		r.lines[i] = newDelayLine(int(r.length[i]) + 64)
		r.feedback[i] = math.Pow(10, -3*ms/decayMS)
	}
	return r
}

func (r *reverb) next(x float64) (left, right float64) {
	const damping = 0.3
	r.pre.write(x)
	x = r.highCut.next(r.lowCut.next(r.pre.read(r.preDelay)))
	for i := range r.spread {
		x = r.spread[i].next(x)
	}
	if r.phase += r.step; r.phase > 2*math.Pi {
		r.phase -= 2 * math.Pi
	}
	sin, cos := math.Sincos(r.phase)
	swing := [4]float64{sin, cos, -sin, -cos}
	var out [8]float64
	sum := 0.0
	for i := range r.lines {
		y := r.lines[i].read(r.length[i] + 8*swing[i%4])
		r.damp[i] = y*(1-damping) + r.damp[i]*damping + 1e-20
		out[i] = r.damp[i] * r.feedback[i]
		sum += out[i]
	}
	for i := range r.lines {
		r.lines[i].write(x + out[i] - sum/4)
	}
	return 0.4 * (out[0] - out[2] + out[4] - out[6]), 0.4 * (out[1] - out[3] + out[5] - out[7])
}

// limiter holds the peaks by lowering the volume for an instant, instead of flattening the wave, which
// would make a loud voice sound harsh.
type limiter struct {
	reach, release float64
	peak           float64
	gain           float64
}

const ceiling = 0.85

func newLimiter(rate float64) limiter {
	return limiter{reach: 1 - math.Exp(-1/(0.0007*rate)), release: math.Exp(-1 / (0.15 * rate)), gain: 1}
}

// next returns the gain for the samples l and r, one from each side.
func (m *limiter) next(l, r float64) float64 {
	m.peak = max(math.Abs(l), math.Abs(r), m.peak*m.release)
	m.gain += (min(1, ceiling/max(m.peak, 1e-6)) - m.gain) * m.reach
	return m.gain
}
