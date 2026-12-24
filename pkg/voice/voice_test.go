package voice

import (
	"math"
	"testing"
	"time"
)

const rate = 48000

// sing gera uma voz sintética (harmônicos passando por duas ressonâncias) na altura midi(t).
func sing(seconds, level float64, midi func(t float64) float64) []float32 {
	out := make([]float32, int(seconds*rate))
	phase := 0.0
	for i := range out {
		hz := 440 * math.Exp2((midi(float64(i)/rate)-69)/12)
		phase += 2 * math.Pi * hz / rate
		x := 0.0
		for h := 1.0; h*hz < 5000; h++ {
			f := h * hz
			amp := 1/(1+math.Pow((f-600)/250, 2)) + 0.5/(1+math.Pow((f-1200)/300, 2)) + 0.05
			x += amp / math.Sqrt(h) * math.Sin(h*phase)
		}
		out[i] = float32(level * x / 3)
	}
	return out
}

func process(p *Processor, in []float32) []float32 {
	out := make([]float32, 2*len(in))
	for i := 0; i < len(in); i += 480 {
		end := min(i+480, len(in))
		p.Process(in[i:end], out[2*i:2*end])
	}
	return out
}

// sungNotes mede as notas de um som estéreo, a cada 10 ms, sem o começo.
func sungNotes(stereo []float32) []float64 {
	t := newPitchTracker(rate)
	var out []float64
	for i := 0; i < len(stereo)/2; i++ {
		t.write(float64(stereo[2*i]))
		if i%480 == 0 && i > rate/2 && t.detect() {
			out = append(out, 69+12*math.Log2(rate/t.period/440))
		}
	}
	return out
}

func worst(notes []float64, want float64) float64 {
	w := 0.0
	for _, n := range notes {
		w = max(w, math.Abs(n-want))
	}
	return w
}

func TestTunesToTheMelody(t *testing.T) {
	major := Target{Scale: [12]bool{true, false, true, false, true, true, false, true, false, true, false, true}}
	for _, tc := range []struct {
		name   string
		effect Effect
		sung   float64
		target Target
		want   float64
	}{
		{"pouco baixo", Tuned, 59.6, Target{Notes: []int{60}}, 60},
		{"dois semitons acima", Tuned, 64.1, Target{Notes: []int{62}}, 62},
		{"uma oitava abaixo da melodia", Tuned, 47.5, Target{Notes: []int{60}}, 48},
		{"voz aguda", Tuned, 76.6, Target{Notes: []int{64}}, 76},
		{"a mais próxima de duas", Tuned, 63.7, Target{Notes: []int{60, 64}}, 64},
		{"longe da melodia fica na escala", Tuned, 65.8, Target{Notes: []int{60}, Scale: major.Scale}, 65},
		{"sem melodia vai ao semitom", Autotune, 61.3, Target{}, 61},
		{"autotune de longe", Autotune, 65.2, Target{Notes: []int{60}}, 60},
		{"grave", Autotune, 41.4, Target{Notes: []int{53}}, 41},
	} {
		p := NewProcessor(rate, NewControls())
		p.SetEffect(tc.effect)
		// Sem ambiência, para medir só a afinação.
		dry := *p.effect.Load()
		dry.reverb, dry.chorus = 0, 0
		p.effect.Store(&dry)
		p.SetTarget(tc.target)
		notes := sungNotes(process(p, sing(1.5, 0.3, func(float64) float64 { return tc.sung })))
		if len(notes) < 80 || worst(notes, tc.want) > 0.12 {
			t.Errorf("%s: %d medidas, erro de até %.2f semitom", tc.name, len(notes), worst(notes, tc.want))
		}
	}
}

func TestReverbKeepsThePitch(t *testing.T) {
	p := NewProcessor(rate, NewControls())
	p.SetTarget(Target{Notes: []int{60}})
	p.SetEffect(Reverb)
	notes := sungNotes(process(p, sing(1.5, 0.3, func(float64) float64 { return 57.5 })))
	if len(notes) < 50 || worst(notes, 57.5) > 0.15 {
		t.Errorf("a voz mudou de altura: %.2f", worst(notes, 57.5))
	}
}

// Uma emenda malfeita aparece como um salto entre duas amostras.
func TestNoClicks(t *testing.T) {
	vibrato := func(t float64) float64 { return 60 + 3*t + 0.4*math.Sin(2*math.Pi*5.5*t) }
	in := sing(3, 0.3, vibrato)
	jump := func(x []float32, stride int) (j, peak float64) {
		for i := 2*stride + rate/5*stride; i < len(x); i += stride {
			j = max(j, math.Abs(float64(x[i]-2*x[i-stride]+x[i-2*stride])))
			peak = max(peak, math.Abs(float64(x[i])))
		}
		return j, peak
	}
	inJump, inPeak := jump(in, 1)
	for _, e := range Effects {
		p := NewProcessor(rate, NewControls())
		p.SetEffect(e)
		p.SetTarget(Target{Notes: []int{60, 62, 64, 65, 67}})
		outJump, peak := jump(process(p, in), 2)
		if peak > 1 || outJump/peak > 2.5*inJump/inPeak {
			t.Errorf("%s: pico %.2f, salto de %.3f do pico (a voz original tem %.3f)", e, peak, outJump/peak, inJump/inPeak)
		}
	}
}

func rms(x []float32) float64 {
	s := 0.0
	for _, v := range x {
		s += float64(v) * float64(v)
	}
	return math.Sqrt(s / float64(len(x)))
}

func TestLevels(t *testing.T) {
	loud := func(level float64) float64 {
		p := NewProcessor(rate, NewControls())
		p.SetEffect(Reverb)
		return rms(process(p, sing(2, level, func(float64) float64 { return 60 }))[2*rate:])
	}
	quiet, strong := loud(0.03), loud(0.6)
	if ratio := strong / quiet; ratio > 6 || ratio < 1 {
		t.Errorf("a diferença de 20 vezes deveria encolher, ficou em %.1f", ratio)
	}
	hum := sing(2, 0.002, func(float64) float64 { return 45 })
	p := NewProcessor(rate, NewControls())
	p.SetEffect(Reverb)
	if got := rms(process(p, hum)[2*rate:]); got > 1e-4 {
		t.Errorf("o ruído do microfone parado passou: %g", got)
	}
}

func TestSurvivesBadInput(t *testing.T) {
	p := NewProcessor(44100, NewControls())
	p.SetEffect(Autotune)
	nan := float32(math.NaN())
	in := make([]float32, 44100)
	for i := range in {
		in[i] = []float32{nan, 9, -9, float32(math.Inf(1)), 0}[i%5]
	}
	out := append(process(p, in), process(p, sing(1, 0.3, func(float64) float64 { return 60 }))...)
	for _, v := range out {
		if !(v >= -1 && v <= 1) {
			t.Fatalf("saída inválida: %v", v)
		}
	}
}

// Dez milissegundos de som precisam de bem menos que isso para ficarem prontos.
func TestFastEnough(t *testing.T) {
	p := NewProcessor(rate, NewControls())
	p.SetEffect(Tuned)
	in := sing(2, 0.3, func(float64) float64 { return 45 })
	start := time.Now()
	process(p, in)
	if took := time.Since(start); took > time.Second {
		t.Errorf("2 s de voz levaram %v", took)
	} else {
		t.Logf("2 s de voz em %v", took)
	}
}
