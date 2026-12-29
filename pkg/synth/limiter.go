package synth

import (
	"math"

	"pioke/pkg/model"
)

const (
	limiterBlock = 512 // samples
	// limiterCeiling is the maximum that comes out: above realPeak, so that a small difference in
	// the estimate of the peak goes through without changing anything.
	limiterCeiling = 0.98
	// limiterRelease is how much the volume can rise from one block to the next after a peak: it is
	// back to normal in about half a second, without being heard.
	limiterRelease = 1.02
)

// limiter applies a fixed volume and lowers it for a moment only where the sound would go past the
// maximum. Within each block the volume changes in a straight line, so that the change does not
// click.
type limiter struct {
	gain float64 // normal volume
	last float64 // volume at the end of the previous block
}

func newLimiter(gain float64) *limiter { return &limiter{gain: gain, last: gain} }

// allowed returns the highest volume at which the block fits.
func (l *limiter) allowed(left, right []float32) float64 {
	var peak float32
	for i := range left {
		peak = max(peak, left[i], -left[i], right[i], -right[i])
	}
	if float64(peak)*l.gain <= limiterCeiling {
		return l.gain
	}
	return limiterCeiling / float64(peak)
}

// apply adjusts a block, knowing how much fits in it and in the next one.
func (l *limiter) apply(left, right []float32, allowed, next float64) {
	from := min(l.last, allowed)
	to := min(allowed, next, from*limiterRelease)
	step := (to - from) / float64(len(left))
	for i := range left {
		g := float32(from + step*float64(i))
		left[i] *= g
		right[i] *= g
	}
	l.last = to
}

// peakEstimateBias corrects the estimate of the peak, which tends to come out a little below the
// real one.
const peakEstimateBias = 0.92

// renderReal generates the song with the real timbre, from start to finish.
func (st *Stream) renderReal(s *model.Karaoke, guideGain float64) error {
	p, err := planReal(s, guideGain)
	if err != nil {
		return err
	}
	peak, err := p.estimatePeak()
	if err != nil {
		return err
	}
	r, err := p.renderer()
	if err != nil {
		return err
	}
	gain := 1.0 // the estimated parts may be silent, and then the limiter takes care of the rest
	if peak > 0 {
		gain = realPeak * peakEstimateBias / peak
	}

	total := sampleAt(p.endMS + tailMS)
	fade := min(sampleAt(tailMS/2), total)
	st.begin(total * bytesPerFrame)
	defer st.finish()

	type block struct {
		left, right []float32
		allowed     float64
	}
	l := newLimiter(gain)
	generate := func(b *block, size int) {
		b.left, b.right = b.left[:size], b.right[:size]
		r.next(b.left, b.right)
		b.allowed = l.allowed(b.left, b.right)
	}
	now := &block{left: make([]float32, limiterBlock), right: make([]float32, limiterBlock)}
	next := &block{left: make([]float32, limiterBlock), right: make([]float32, limiterBlock)}
	generate(now, min(limiterBlock, total))
	pending := 0 // bytes ready but not yet reported
	for pos := 0; pos < total; {
		size := len(now.left)
		after := math.Inf(1)
		if rest := total - pos - size; rest > 0 {
			generate(next, min(limiterBlock, rest))
			after = next.allowed
		}
		l.apply(now.left, now.right, now.allowed, after)
		for i := range now.left {
			g := float32(math.MaxInt16)
			if left := total - 1 - pos - i; left < fade {
				g *= float32(left) / float32(fade)
			}
			at := (pos + i) * bytesPerFrame
			putSample(st.pcm[at:], now.left[i]*g)
			putSample(st.pcm[at+2:], now.right[i]*g)
		}
		pos += size
		pending += size * bytesPerFrame
		now, next = next, now
		if pending >= 16*limiterBlock*bytesPerFrame || pos == total {
			if !st.advance(pending) {
				return nil
			}
			pending = 0
		}
	}
	return nil
}
