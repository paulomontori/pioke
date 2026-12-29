package voice

import (
	"math"
	"slices"
)

const (
	lowestHz  = 70
	highestHz = 900

	// A afinação é procurada numa versão com 1/decimation das amostras, e só acertada na original.
	decimation = 4
	// voicedBelow é a diferença entre um período e o seguinte, de 0 a 1, até a qual o som é uma nota.
	voicedBelow = 0.15
	// stillVoicedBelow vale para quem já estava cantando: uma nota soprosa não pode ficar entrando e saindo da
	// afinação.
	stillVoicedBelow = 0.35
)

// pitchTracker mede o período da voz pelo método YIN.
type pitchTracker struct {
	rate   float64
	full   []float64 // anel com as últimas amostras
	pos    int
	period float64 // em amostras; vale o último encontrado

	minLag, maxLag int
	window         int
	low            []float64 // últimas amostras, decimadas, em ordem
	diff           []float64
	recent         []float64 // as últimas amostras em ordem, para o acerto fino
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

// detect atualiza period e informa se há uma nota sendo cantada.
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

	// Compara o fim do sinal com ele mesmo atrasado, e divide pela média até ali.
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
	// O primeiro vale quase tão fundo quanto o mais fundo é o período: os seguintes são múltiplos dele, e um
	// bem mais raso antes é uma ressonância.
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

	// Um salto isolado costuma ser engano de oitava.
	if t.silent > 4 {
		t.history = [3]float64{period, period, period}
	}
	t.silent = 0
	t.history = [3]float64{t.history[1], t.history[2], period}
	a, b, c := t.history[0], t.history[1], t.history[2]
	t.period = max(min(a, b), min(max(a, b), c))
	if math.Abs(math.Log2(t.period/period)) < 0.08 {
		t.period = period // sem salto, vale a medida mais nova
	}
	return true
}

// refine acha o período nas amostras originais, em torno de near.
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

// shifter muda a altura da voz sem mudar o timbre, pelo método PSOLA: recorta a voz em grãos de dois períodos,
// que se cruzam suavemente, e os repete mais juntos (mais agudo) ou mais afastados (mais grave). Cada grão sai
// como entrou, então as ressonâncias da boca, que fazem a voz parecer a da própria pessoa, ficam no lugar. Para
// não faltar nem sobrar som, um período é repetido ou pulado de vez em quando.
//
// Um grão começa a tocar enquanto ainda está chegando, então o atraso fica entre zero e pouco mais de um período.
type shifter struct {
	buf  []float64
	mask int
	now  float64 // amostras recebidas

	grains []grain
	mark   float64 // centro, na entrada, do último grão
	center float64 // centro, na saída, do último grão
	// nudge desloca o próximo grão, na entrada e na saída por igual, para ele se centrar no pulso da voz.
	nudge float64
}

type grain struct {
	offset      float64 // quanto a saída está atrasada em relação à entrada
	center      float64 // na saída
	left, right float64 // duração de cada metade
	gain        float64
}

const shifterMargin = 3 // amostras de que hermite precisa à frente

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

// launch cria o grão com centro em center na saída.
func (s *shifter) launch(center, ratio, period float64) {
	mark := s.mark + period + s.nudge
	for center-mark < shifterMargin {
		mark -= period
	}
	for center-mark > shifterMargin+1.3*period { // a folga evita pular e repetir sem parar na mesma altura
		mark += period
	}
	if n := len(s.grains); n > 0 {
		// O grão anterior some no mesmo tempo em que este aparece: na altura original, a soma é a própria voz.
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

// pulseAfter diz a que distância de mark está o pulso mais próximo da voz, pelo centro da energia do último
// período. Um grão precisa ter o pulso no meio: com um em cada ponta, ao afastar os grãos eles sairiam em dobro.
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
