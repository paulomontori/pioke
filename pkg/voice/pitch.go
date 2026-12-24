package voice

import "math"

const (
	lowestHz  = 70
	highestHz = 900

	// A afinação é procurada numa versão com 1/decimation das amostras, e só acertada na original.
	decimation = 4
	// voicedBelow é a diferença entre um período e o seguinte, de 0 a 1, até a qual o som é uma nota.
	voicedBelow = 0.18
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
		// O primeiro vale fundo é o período; os seguintes são múltiplos dele.
		if lag < 0 && d-1 > t.minLag && t.diff[d-1] < voicedBelow && t.diff[d] >= t.diff[d-1] {
			lag = d - 1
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

// shifter muda a altura da voz lendo um atraso que encolhe ou cresce. Quando o atraso chega ao limite, pula
// exatamente um período da voz, onde a onda se repete, e a emenda não se ouve.
type shifter struct {
	buf   []float64
	mask  int
	pos   int
	delay float64
	old   float64 // atraso de antes do pulo
	fade  int     // amostras que faltam da emenda
}

const (
	fadeLen  = 160
	minDelay = 80 // cobre o que o atraso encolhe durante a emenda
)

func newShifter(rate float64) *shifter {
	size := 1
	for size < int(rate/lowestHz)*3+fadeLen+minDelay {
		size *= 2
	}
	return &shifter{buf: make([]float64, size), mask: size - 1, delay: minDelay}
}

func (s *shifter) next(x, ratio, period float64) float64 {
	s.buf[s.pos&s.mask] = x
	s.pos++
	step := 1 - ratio
	s.delay += step
	out := s.read(s.delay)
	if s.fade > 0 {
		s.old += step
		mix := float64(s.fade) / fadeLen
		out = out*(1-mix) + s.read(s.old)*mix
		s.fade--
		return out
	}
	switch {
	case s.delay < minDelay:
		s.old, s.delay, s.fade = s.delay, s.delay+period, fadeLen
	case s.delay > minDelay+period+1:
		s.old, s.delay, s.fade = s.delay, s.delay-period, fadeLen
	}
	return out
}

// read interpola a amostra de delay amostras atrás.
func (s *shifter) read(delay float64) float64 {
	return hermite(s.buf, s.mask, float64(s.pos-1)-delay)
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
