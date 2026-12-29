package voice

import (
	"math"
	"testing"
)

const rate = 48000

// sing generates a synthetic voice (harmonics going through two resonances) at pitch midi(t).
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

// sungNotes measures the notes of a stereo sound, every 10 ms, without the start.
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
		{"slightly flat", Tuned, 59.6, Target{Notes: []int{60}}, 60},
		{"two semitones above", Tuned, 64.1, Target{Notes: []int{62}}, 62},
		{"an octave below the melody", Tuned, 47.5, Target{Notes: []int{60}}, 48},
		{"high voice", Tuned, 76.6, Target{Notes: []int{64}}, 76},
		{"the nearest of two", Tuned, 63.7, Target{Notes: []int{60, 64}}, 64},
		{"far from the melody it stays in the scale", Tuned, 65.8, Target{Notes: []int{60}, Scale: major.Scale}, 65},
		{"without a melody it goes to the semitone", Autotune, 61.3, Target{}, 61},
		{"autotune from afar", Autotune, 65.2, Target{Notes: []int{60}}, 60},
		{"low", Autotune, 41.4, Target{Notes: []int{53}}, 41},
	} {
		p := NewProcessor(rate, NewControls())
		p.SetEffect(tc.effect)
		// Without ambience, to measure only the tuning.
		dry := *p.effect.Load()
		dry.reverb, dry.chorus = 0, 0
		p.effect.Store(&dry)
		p.SetTarget(tc.target)
		notes := sungNotes(process(p, sing(1.5, 0.3, func(float64) float64 { return tc.sung })))
		if len(notes) < 80 || worst(notes, tc.want) > 0.12 {
			t.Errorf("%s: %d measurements, error of up to %.2f semitones", tc.name, len(notes), worst(notes, tc.want))
		}
	}
}

// spectrum measures a voice at the note midi: how far the voice is above the dirt between the harmonics,
// in dB, and the center of the timbre, in Hz.
func spectrum(x []float32, stride int, midi float64) (clean, center float64) {
	x = x[len(x)/3:]
	n := len(x) / stride
	power := func(hz float64) float64 {
		var re, im float64
		for i := range n {
			sin, cos := math.Sincos(2 * math.Pi * hz * float64(i) / rate)
			w := float64(x[i*stride]) * (0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n)))
			re, im = re+w*cos, im+w*sin
		}
		return re*re + im*im
	}
	f0 := 440 * math.Exp2((midi-69)/12)
	var voice, dirt float64
	for h := 1.0; h*f0 < 2500; h++ {
		p := power(h * f0)
		voice += p
		center += p * h * f0
		for _, off := range []float64{0.3, 0.5, 0.7} {
			dirt += power((h+off)*f0) / 3
		}
	}
	return 10 * math.Log10(voice/dirt), center / voice
}

// The pitch correction must not click, which dirties the spectrum between the harmonics, nor move the
// resonances, which makes the voice nasal.
func TestTuningKeepsTheVoiceNatural(t *testing.T) {
	still := func(midi float64) func(float64) float64 { return func(float64) float64 { return midi } }
	_, natural := spectrum(sing(1.5, 0.3, still(60)), 1, 60)
	for _, sung := range []float64{57, 58.7, 60.4, 61.8, 63.2} {
		p := NewProcessor(rate, NewControls())
		p.SetEffect(Autotune)
		dry := *p.effect.Load()
		dry.reverb = 0
		p.effect.Store(&dry)
		p.nasal, p.air = biquad{b0: 1}, biquad{b0: 1}
		p.SetTarget(Target{Notes: []int{60}})
		clean, center := spectrum(process(p, sing(1.5, 0.3, still(sung))), 2, 60)
		if clean < 35 || math.Abs(center/natural-1) > 0.08 {
			t.Errorf("singing %.1f: %.0f dB above the dirt, timbre at %.0f Hz (the natural one is %.0f)", sung, clean, center, natural)
		}
	}
}

func TestReverbKeepsThePitch(t *testing.T) {
	p := NewProcessor(rate, NewControls())
	p.SetTarget(Target{Notes: []int{60}})
	p.SetEffect(Reverb)
	notes := sungNotes(process(p, sing(1.5, 0.3, func(float64) float64 { return 57.5 })))
	if len(notes) < 50 || worst(notes, 57.5) > 0.15 {
		t.Errorf("the voice changed pitch: %.2f", worst(notes, 57.5))
	}
}

// A bad splice shows up as a jump between two samples.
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
			t.Errorf("%s: peak %.2f, jump of %.3f of the peak (the original voice has %.3f)", e, peak, outJump/peak, inJump/inPeak)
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
		t.Errorf("the 20-fold difference should shrink, it was %.1f", ratio)
	}
	hum := sing(2, 0.002, func(float64) float64 { return 45 })
	p := NewProcessor(rate, NewControls())
	p.SetEffect(Reverb)
	if got := rms(process(p, hum)[2*rate:]); got > 1e-4 {
		t.Errorf("the noise of the idle microphone got through: %g", got)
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
			t.Fatalf("invalid output: %v", v)
		}
	}
}

// One second of voice per iteration: it needs much less than that to keep up with the singer.
func BenchmarkTuned(b *testing.B) {
	p := NewProcessor(rate, NewControls())
	p.SetEffect(Tuned)
	in := sing(1, 0.3, func(float64) float64 { return 45 })
	for b.Loop() {
		process(p, in)
	}
}
