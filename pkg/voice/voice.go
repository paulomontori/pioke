// Package voice transforma a voz de quem canta enquanto ela passa: nivela o volume, afina, dobra e põe
// ambiência. Trabalha amostra a amostra, com poucos milissegundos de atraso, e não conhece o microfone nem a
// saída de som (ver pkg/audio).
package voice

import (
	"math"
	"sync/atomic"
)

// Effect é o efeito escolhido.
type Effect string

const (
	Off      Effect = "off"
	Reverb   Effect = "reverb"   // ambiência de sala
	Chorus   Effect = "chorus"   // voz dobrada
	Tuned    Effect = "tuned"    // puxa para a nota certa sem chamar atenção
	Autotune Effect = "autotune" // gruda na nota, com o som robótico conhecido
)

// Effects são os efeitos, na ordem em que as telas os alternam.
var Effects = []Effect{Off, Reverb, Chorus, Tuned, Autotune}

// ParseEffect retorna o efeito com esse nome; ok é false se ele não existe.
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
	glideMS        float64 // em quanto tempo a voz chega à nota
	reach          float64 // até quantos semitons a voz é puxada para a melodia
}

var recipes = map[Effect]recipe{
	Off:      {},
	Reverb:   {reverb: 0.34},
	Chorus:   {reverb: 0.18, chorus: 0.42},
	Tuned:    {reverb: 0.28, chorus: 0.12, tune: true, glideMS: 45, reach: 4},
	Autotune: {reverb: 0.22, tune: true, glideMS: 6, reach: 6},
}

// Target é para onde a afinação leva a voz.
type Target struct {
	Notes []int    // notas da melodia neste momento (MIDI, em qualquer oitava)
	Scale [12]bool // notas da música, para quando a melodia não ajuda; toda falsa = qualquer semitom
}

// Controls são os ajustes de um Processor, que podem mudar a qualquer momento, de qualquer goroutine.
type Controls struct {
	effect atomic.Pointer[recipe]
	volume atomic.Uint64 // float64
	target atomic.Pointer[Target]
}

// NewControls começa sem efeito, no volume normal.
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

// SetVolume muda o volume da voz; 1 é o normal.
func (c *Controls) SetVolume(v float64) { c.volume.Store(math.Float64bits(v)) }

func (c *Controls) SetTarget(t Target) { c.target.Store(&t) }

// Processor aplica os efeitos. Process deve ser chamada de uma goroutine só.
type Processor struct {
	*Controls

	lowCut, nasal, air biquad
	level              leveler
	pitch              *pitchTracker
	shift              *shifter
	chorus             *chorus
	reverb             *reverb
	limiter            limiter

	since          int     // amostras desde a última medida de afinação
	cents          float64 // correção em uso
	wantCents      float64
	lastNote       float64 // última nota escolhida, para não oscilar entre duas
	glideMS        float64
	glide          float64
	rate           float64
	gain           float64 // volume suavizado
	wetTune        float64 // quanto da voz passa pela afinação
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

// Process lê a voz de in e escreve em out o som estéreo, intercalado, com o dobro do tamanho.
func (p *Processor) Process(in, out []float32) {
	fx, target := p.effect.Load(), p.target.Load()
	volume := math.Float64frombits(p.volume.Load())
	if fx.glideMS != p.glideMS {
		p.glideMS = fx.glideMS
		p.glide = 1 - math.Exp(-1000/(max(fx.glideMS, 1)*p.rate))
	}
	const smooth = 0.0005 // para as trocas de volume e efeito não estalarem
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

// pitchEvery é de quantas em quantas amostras a afinação é medida (cerca de 5 ms).
const pitchEvery = 256

func (p *Processor) retune(fx *recipe, target *Target) {
	voiced := p.pitch.detect()
	if !fx.tune {
		p.wantCents, p.lastNote = 0, math.NaN()
		return
	}
	if !voiced {
		if p.pitch.silent > 3 { // consoante: passa como veio
			p.wantCents = 0
		}
		return
	}
	sung := 69 + 12*math.Log2(p.rate/p.pitch.period/440)
	p.lastNote = nearestNote(sung, p.lastNote, fx.reach, target)
	p.wantCents = 100 * (p.lastNote - sung)
}

// nearestNote escolhe a nota para onde levar a voz, que está em sung: a da melodia mais próxima, em qualquer
// oitava, se está ao alcance, ou a mais próxima da escala. Entre duas quase à mesma distância, fica com last.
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

// limit arredonda os picos curtos demais para o limiter.
func limit(x float64) float64 {
	const knee = 0.88
	a := math.Abs(x)
	if a <= knee {
		return x
	}
	return math.Copysign(knee+(1-knee)*math.Tanh((a-knee)/(1-knee)), x)
}
