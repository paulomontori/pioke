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
	attack, release, slow float64
	env                   float64 // recent volume
	hold, holdLen         int
	gate, gain            float64
}

const (
	targetLevel = 0.16  // -16 dB
	gateOpen    = 0.006 // -44 dB; below half of that, after a while, silence
	maxBoost    = 5.0   // +14 dB: more than that brings feedback
	minBoost    = 0.35
)

func newLeveler(rate float64) leveler {
	per := func(ms float64) float64 { return 1 - math.Exp(-1000/(ms*rate)) }
	return leveler{attack: per(5), release: per(150), slow: per(60), holdLen: int(rate * 0.25), gain: 1}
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
	rate := l.slow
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
}

func newChorus(rate float64) *chorus {
	return &chorus{
		buf:    make([]float64, 1<<13),
		step:   [2]float64{2 * math.Pi * 0.7 / rate, 2 * math.Pi * 1.1 / rate},
		phase:  [2]float64{0, 2},
		depth:  0.0022 * rate,
		center: [2]float64{0.014 * rate, 0.021 * rate},
	}
}

func (c *chorus) next(x float64) (l, r float64) {
	mask := len(c.buf) - 1
	c.buf[c.pos&mask] = x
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

// reverb is a room in the Freeverb design: comb filters in parallel and all-pass filters in series.
type reverb struct {
	pre       []float64
	prePos    int
	tone      biquad
	combs     [2][8]comb
	allpasses [2][4]allpass
}

type comb struct {
	buf  []float64
	pos  int
	damp float64
}

type allpass struct {
	buf []float64
	pos int
}

func newReverb(rate float64) *reverb {
	r := &reverb{pre: make([]float64, int(0.018*rate)), tone: highPass(rate, 220)}
	size := func(n, side int) int { return int(float64(n+side*23) * rate / 44100) }
	for side := range 2 {
		for i, n := range []int{1116, 1188, 1277, 1356, 1422, 1491, 1557, 1617} {
			r.combs[side][i].buf = make([]float64, size(n, side))
		}
		for i, n := range []int{556, 441, 341, 225} {
			r.allpasses[side][i].buf = make([]float64, size(n, side))
		}
	}
	return r
}

func (r *reverb) next(x float64) (left, right float64) {
	const (
		feedback = 0.82
		damping  = 0.35
	)
	x, r.pre[r.prePos] = r.pre[r.prePos], x
	if r.prePos++; r.prePos == len(r.pre) {
		r.prePos = 0
	}
	x = r.tone.next(x) * 0.12
	var out [2]float64
	for side := range out {
		sum := 0.0
		for i := range r.combs[side] {
			c := &r.combs[side][i]
			y := c.buf[c.pos]
			c.damp = y*(1-damping) + c.damp*damping + 1e-20
			c.buf[c.pos] = x + c.damp*feedback
			if c.pos++; c.pos == len(c.buf) {
				c.pos = 0
			}
			sum += y
		}
		for i := range r.allpasses[side] {
			a := &r.allpasses[side][i]
			y := a.buf[a.pos]
			a.buf[a.pos] = sum + y*0.5
			if a.pos++; a.pos == len(a.buf) {
				a.pos = 0
			}
			sum = y - sum
		}
		out[side] = sum
	}
	return out[0], out[1]
}
