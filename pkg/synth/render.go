package synth

import (
	"encoding/binary"
	"math"
	"slices"
)

// Formato do PCM gerado por este pacote.
const (
	SampleRate     = 44100
	ChannelCount   = 2
	BytesPerSample = 2 // 16-bit
)

// Segment representa um trecho de áudio contínuo: uma nota/acorde sustentado (Freqs não vazio)
// ou um silêncio (Freqs vazio), com duração em milissegundos.
type Segment struct {
	Freqs      []float64
	DurationMS int64
}

const (
	// noteLevel é a amplitude de pico de uma linha sozinha; a folga evita que a soma de algumas linhas
	// estoure.
	noteLevel = 0.24
	// accompanimentGain deixa o acompanhamento atrás da melodia.
	accompanimentGain = 0.45
	// backingGain é o volume do acompanhamento quando toca sem a melodia guia.
	backingGain = 0.8
)

// sequenceRenderer soma em out o som de uma linha de segmentos, multiplicado por gain.
type sequenceRenderer func(out []float32, segments []Segment, gain float64)

// sampleAt converte um instante em ms para um índice de amostra. Os segmentos são posicionados sempre
// a partir do início da linha, para o arredondamento não acumular ao longo da música.
func sampleAt(ms int64) int { return int(ms * SampleRate / 1000) }

func totalSamples(segments []Segment) int {
	var ms int64
	for _, seg := range segments {
		ms += max(seg.DurationMS, 0)
	}
	return sampleAt(ms)
}

// RenderSequence sintetiza uma sequência de segmentos (notas, acordes e silêncios) como um único
// buffer PCM estéreo de 16 bits: uma linha por vez (ex: só a melodia).
//
// Cada nota é síntese aditiva (fundamental + harmônicos com peso decrescente, ver
// HarmonicAmplitudes) em vez de uma senoide pura.
func RenderSequence(segments []Segment) []byte { return renderAlone(segments, addSequence) }

func renderAlone(segments []Segment, render sequenceRenderer) []byte {
	out := make([]float32, totalSamples(segments))
	render(out, segments, 1)
	return toPCM(out)
}

const (
	attackSec  = 0.015 // subida ao sair do silêncio
	releaseSec = 0.030 // descida ao entrar no silêncio
	retakeSec  = 0.020 // recuo e retomada entre duas notas seguidas

	// Depois do ataque a nota cai até sustainLevel, com constante de tempo decaySec: é o que faz cada
	// nota ser ouvida como um evento, e não como um tom contínuo.
	sustainLevel = 0.6
	decaySec     = 0.25

	// Nível a que o som recua antes da nota seguinte. Uma nota repetida precisa recuar bastante, ou as
	// duas soam como uma só; entre notas diferentes a mudança de altura já as separa, e um recuo leve
	// mantém a melodia ligada.
	repeatDip = 0.15
	legatoDip = 0.6
)

// addSequence é o motor aditivo. Entre notas seguidas a fase da onda e o nível de volume são
// contínuos, o que evita estalos.
func addSequence(out []float32, segments []Segment, gain float64) {
	tables := buildWaveTables(HarmonicAmplitudes)
	var phases []float64 // em ciclos, 0 a 1
	level := 0.0         // nível em que a nota anterior terminou
	var cursorMS int64

	for si, seg := range segments {
		if seg.DurationMS <= 0 {
			continue
		}
		start := sampleAt(cursorMS)
		cursorMS += seg.DurationMS
		n := min(sampleAt(cursorMS), len(out)) - start
		if n <= 0 {
			break
		}
		if len(seg.Freqs) == 0 {
			phases, level = nil, 0
			continue
		}
		if len(phases) != len(seg.Freqs) {
			phases = make([]float64, len(seg.Freqs))
		}

		attack := attackSec
		if level > 0 {
			attack = retakeSec
		}
		dip, tail := 0.0, releaseSec
		if si+1 < len(segments) && len(segments[si+1].Freqs) > 0 {
			dip, tail = legatoDip, retakeSec
			if slices.Equal(segments[si+1].Freqs, seg.Freqs) {
				dip = repeatDip
			}
		}
		attackN := min(int(attack*SampleRate), n/2)
		tailN := min(int(tail*SampleRate), n/2)

		envelope := make([]float32, n)
		decay, decayStep := 1.0, math.Exp(-1/(decaySec*SampleRate))
		last := 0.0
		for i := range envelope {
			e := sustainLevel + (1-sustainLevel)*decay
			decay *= decayStep
			if i < attackN {
				x := float64(i) / float64(attackN)
				e *= x
				e += level * (1 - x)
			}
			if left := n - i; left <= tailN {
				x := float64(left) / float64(tailN)
				e *= dip + (1-dip)*x
			}
			last = e
			envelope[i] = float32(e)
		}
		level = 0
		if dip > 0 {
			level = last
		}

		scale := float32(gain * noteLevel / float64(len(seg.Freqs)))
		for vi, freq := range seg.Freqs {
			table := tables.forFrequency(freq)
			phase, step := phases[vi], freq/SampleRate
			for i, e := range envelope {
				out[start+i] += table.at(phase) * e * scale
				phase += step
				if phase >= 1 {
					phase -= math.Floor(phase)
				}
			}
			phases[vi] = phase
		}
	}
}

// mix sintetiza cada linha com render e soma tudo: a melodia com melodyGain e as outras com
// accompanimentGain. O áudio dura pelo menos minMS.
func mix(render sequenceRenderer, melody []Segment, melodyGain float64, accompaniment [][]Segment, accompanimentGain float64, minMS int64) []byte {
	size := max(totalSamples(melody), sampleAt(minMS))
	for _, segs := range accompaniment {
		size = max(size, totalSamples(segs))
	}
	out := make([]float32, size)
	render(out, melody, melodyGain)
	for _, segs := range accompaniment {
		render(out, segs, accompanimentGain)
	}
	return toPCM(out)
}

// toPCM converte amostras mono em PCM estéreo 16-bit. Se o pico estourar o range de int16, o volume
// da música inteira é reduzido até caber, em vez de cortar os picos, o que soaria como distorção.
func toPCM(samples []float32) []byte {
	var peak float32
	for _, v := range samples {
		peak = max(peak, v, -v)
	}
	gain := float32(math.MaxInt16)
	if peak > 1 {
		gain /= peak
	}
	out := make([]byte, len(samples)*BytesPerSample*ChannelCount)
	for i, v := range samples {
		putSample(out[4*i:], v*gain)   // esquerdo
		putSample(out[4*i+2:], v*gain) // direito
	}
	return out
}

func putSample(b []byte, v float32) { binary.LittleEndian.PutUint16(b, uint16(int16(v))) }
