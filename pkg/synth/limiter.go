package synth

import (
	"math"

	"pioke/pkg/model"
)

const (
	limiterBlock = 512 // amostras
	// limiterCeiling é o máximo que sai: acima de realPeak, para uma pequena diferença na estimativa do pico
	// passar sem mudar nada.
	limiterCeiling = 0.98
	// limiterRelease é quanto o volume pode subir de um bloco para o outro depois de um pico: volta ao normal
	// em cerca de meio segundo, sem se ouvir.
	limiterRelease = 1.02
)

// limiter aplica um volume fixo e o reduz por um instante só onde o som passaria do máximo. Dentro de cada
// bloco o volume varia em linha reta, para a mudança não estalar.
type limiter struct {
	gain float64 // volume normal
	last float64 // volume no fim do bloco anterior
}

func newLimiter(gain float64) *limiter { return &limiter{gain: gain, last: gain} }

// allowed retorna o maior volume em que o bloco cabe.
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

// apply ajusta um bloco, sabendo quanto cabe nele e no seguinte.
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

// peakEstimateBias corrige a estimativa do pico, que costuma sair um pouco abaixo do real.
const peakEstimateBias = 0.92

// renderReal gera a música com o timbre real, do começo ao fim.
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
	gain := 1.0 // os trechos estimados podem ser mudos, e aí o limitador cuida do resto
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
	pending := 0 // bytes prontos ainda não informados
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
