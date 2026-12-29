package voice

import (
	"math"
	"slices"
)

const (
	lowestHz  = 70
	highestHz = 900

	// The pitch is searched for in a version with 1/decimation of the samples, and only fine-tuned
	// in the original.
	decimation = 4
	// voicedBelow is the difference between one period and the next, from 0 to 1, up to which the
	// sound is a note.
	voicedBelow = 0.15
	// stillVoicedBelow applies to someone who was already singing: a breathy note must not keep going in
	// and out of the pitch correction.
	stillVoicedBelow = 0.35
)

// pitchTracker measures the period of the voice with the YIN method.
type pitchTracker struct {
	rate   float64
	full   []float64 // ring with the last samples
	pos    int
	period float64 // in samples; the last one found is valid

	minLag, maxLag int
	window         int
	low            []float64 // last samples, decimated, in order
	diff           []float64
	recent         []float64 // the last samples in order, for the fine tuning
	history        [3]float64
	silent         int
}

func newPitchTracker(rate float64) *pitchTracker {
	t := &pitchTracker{rate: rate, period: rate / 200, silent: 100}
	t.minLag = int(rate / decimation / highestHz)
	t.maxLag = int(rate/decimation/lowestHz) + 1
	t.window = int(rate / decimation * 0.016)
	t.low = make([]float64, t.window+t.maxLag+1)
	t.diff = make([]float64, t.maxLag+1)
	t.full = make([]float64, (len(t.low)+1)*decimation)
	t.recent = make([]float64, len(t.full))
	return t
}

func (t *pitchTracker) write(x float64) {
	t.full[t.pos] = x
	if t.pos++; t.pos == len(t.full) {
		t.pos = 0
	}
}

// detect updates period and tells whether a note is being sung.
func (t *pitchTracker) detect() bool {
	n := copy(t.recent, t.full[t.pos:])
	copy(t.recent[n:], t.full[:t.pos])

	energy := 0.0
	for i := range t.low {
		sum := 0.0
		for _, v := range t.recent[(i+1)*decimation : (i+2)*decimation] {
			sum += v
		}
		t.low[i] = sum / decimation
		energy += t.low[i] * t.low[i]
	}
	if energy/float64(len(t.low)) < 1e-5 { // -50 dB
		t.silent++
		return false
	}

	// Compare the end of the signal with itself delayed, and divide by the average up to there.
	end := len(t.low)
	limit := voicedBelow
	if t.silent == 0 {
		limit = stillVoicedBelow
	}
	sum, lag := 0.0, -1
	t.diff[0] = 1
	for d := 1; d <= t.maxLag; d++ {
		s := 0.0
		for i := end - t.window; i < end; i++ {
			e := t.low[i] - t.low[i-d]
			s += e * e
		}
		sum += s
		t.diff[d] = 1
		if sum > 0 {
			t.diff[d] = s * float64(d) / sum
		}
	}
	// The first valley almost as deep as the deepest one is the period: the following ones are multiples
	// of it, and a much shallower one before it is a resonance.
	deepest := slices.Min(t.diff[t.minLag:])
	for d := t.minLag + 1; d < t.maxLag && deepest < limit; d++ {
		if t.diff[d] <= deepest+0.1 && t.diff[d] <= t.diff[d-1] && t.diff[d] <= t.diff[d+1] {
			lag = d
			break
		}
	}
	if lag < 0 {
		t.silent++
		return false
	}
	period := t.refine(lag * decimation)

	// An isolated jump is usually an octave mistake.
	if t.silent > 4 {
		t.history = [3]float64{period, period, period}
	}
	t.silent = 0
	t.history = [3]float64{t.history[1], t.history[2], period}
	a, b, c := t.history[0], t.history[1], t.history[2]
	t.period = max(min(a, b), min(max(a, b), c))
	if math.Abs(math.Log2(t.period/period)) < 0.08 {
		t.period = period // without a jump, the newest measurement is valid
	}
	return true
}

// refine finds the period in the original samples, around near.
func (t *pitchTracker) refine(near int) float64 {
	const around = decimation + 1
	end, window := len(t.recent), t.window*decimation
	var s [2*around + 1]float64
	best := 0
	for k := range s {
		d := near - around + k
		for i := end - window; i < end; i++ {
			e := t.recent[i] - t.recent[i-d]
			s[k] += e * e
		}
		if s[k] < s[best] {
			best = k
		}
	}
	period := float64(near - around + best)
	if best > 0 && best < len(s)-1 {
		if den := s[best-1] - 2*s[best] + s[best+1]; den > 0 {
			period += (s[best-1] - s[best+1]) / (2 * den)
		}
	}
	return period
}

// shifter changes the pitch of the voice without changing the timbre, by the PSOLA method: it cuts the
// voice into grains of two periods, which cross smoothly, and repeats them closer together (higher) or
// farther apart (lower). Each grain comes out as it went in, so the resonances of the mouth, which make
// the voice sound like the person's own, stay in place. So that sound is neither missing nor left over, a
// period is repeated or skipped now and then.
//
// A grain starts playing while it is still arriving, so the delay stays between zero and a little over
// one period.
type shifter struct {
	buf  []float64
	mask int
	now  float64 // samples received

	grains []grain
	mark   float64 // center, in the input, of the last grain
	center float64 // center, in the output, of the last grain
	// nudge shifts the next grain, equally in the input and the output, to center it on the pulse of the voice.
	nudge float64
}

type grain struct {
	offset      float64 // how far the output lags behind the input
	center      float64 // in the output
	left, right float64 // length of each half
	gain        float64
}

const shifterMargin = 3 // samples that hermite needs ahead

func newShifter(rate float64) *shifter {
	size := 1
	for size < int(rate/lowestHz)*5 {
		size *= 2
	}
	return &shifter{buf: make([]float64, size), mask: size - 1, grains: make([]grain, 0, 16)}
}

func (s *shifter) next(x, ratio, period float64) float64 {
	s.buf[int(s.now)&s.mask] = x
	s.now++
	at := s.now - 1

	for center := s.center + period/ratio + s.nudge; at >= center-period; center = s.center + period/ratio + s.nudge {
		s.launch(max(center, at), ratio, period)
	}

	out, alive := 0.0, s.grains[:0]
	for _, g := range s.grains {
		d := at - g.center
		if d >= g.right {
			continue
		}
		alive = append(alive, g)
		half := g.right
		if d < 0 {
			half = g.left
		}
		if d > -half {
			out += g.gain * (0.5 + 0.5*math.Cos(math.Pi*d/half)) * hermite(s.buf, s.mask, at-g.offset)
		}
	}
	s.grains = alive
	return out
}

// launch creates the grain centered at center in the output.
func (s *shifter) launch(center, ratio, period float64) {
	mark := s.mark + period + s.nudge
	for center-mark < shifterMargin {
		mark -= period
	}
	for center-mark > shifterMargin+1.3*period { // the slack avoids endlessly skipping and repeating at the same pitch
		mark += period
	}
	if n := len(s.grains); n > 0 {
		// The previous grain fades out in the same time as this one fades in: at the original pitch, the
		// sum is the voice itself.
		if last := &s.grains[n-1]; s.now-1 <= last.center+1 {
			last.right = period
		}
	}
	s.grains = append(s.grains, grain{offset: center - mark, center: center, left: period, right: period, gain: math.Sqrt(1 / ratio)})
	s.mark, s.center = mark, center
	s.nudge = 0
	if ratio != 1 {
		s.nudge = min(max(s.pulseAfter(mark+period, period), -0.2*period), 0.2*period)
	}
}

// pulseAfter tells how far from mark the nearest pulse of the voice is, by the center of energy of the
// last period. A grain needs to have the pulse in the middle: with one at each end, they would come out
// doubled when the grains are moved apart.
func (s *shifter) pulseAfter(mark, period float64) float64 {
	n := int(period)
	var re, im float64
	last := int(s.now) - 1
	for i := range n {
		x := s.buf[(last-i)&s.mask]
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / period)
		re += x * x * cos
		im += x * x * sin
	}
	if re == 0 && im == 0 {
		return 0
	}
	pulse := float64(last) - math.Atan2(im, re)/(2*math.Pi)*period
	d := pulse - mark
	return d - period*math.Round(d/period)
}

func hermite(buf []float64, mask int, at float64) float64 {
	floor := math.Floor(at)
	i, f := int(floor), at-floor
	a, b, c, d := buf[(i-1)&mask], buf[i&mask], buf[(i+1)&mask], buf[(i+2)&mask]
	c1 := (c - a) / 2
	c2 := a - 2.5*b + 2*c - d/2
	c3 := (d-a)/2 + 1.5*(b-c)
	return ((c3*f+c2)*f+c1)*f + b
}
