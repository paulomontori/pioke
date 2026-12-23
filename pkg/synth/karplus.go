package synth

import (
	"math/rand"

	"pioke/pkg/songfile"
)

// KarplusStrongDecay controla o quão rápido a corda "morre" depois de dedilhada: mais perto de
// 1.0 = corda mais viva, tocando por mais tempo; mais perto de 0.9 = mais abafada/curta. Faixa
// útil: ~0.990-0.999.
var KarplusStrongDecay = 0.996

// karplusStrongPluck sintetiza numSamples de uma corda dedilhada na frequência freq usando
// Karplus-Strong: uma linha de atraso do tamanho de um período da onda, inicializada com ruído (a
// excitação do dedilhado) e realimentada por uma média móvel com decaimento. O filtro passa-baixa
// da média suaviza o ruído a cada volta pela linha — o resultado é um ataque brilhante/percussivo
// decaindo pra um tom mais redondo, igual a uma corda dedilhada de verdade, sem precisar de
// envoltória ADSR desenhada à mão.
func karplusStrongPluck(rng *rand.Rand, freq float64, numSamples int) []float64 {
	if freq <= 0 || numSamples <= 0 {
		return nil
	}

	// Uma volta completa pela corda precisa durar exatamente SampleRate/freq amostras, que quase
	// nunca é um número inteiro. O atraso total é a soma de três partes: a linha de atraso
	// (inteira), a média móvel (meia amostra) e um filtro passa-tudo que completa a fração. Sem
	// ele a nota desafina, tanto mais quanto mais aguda.
	const averageDelay = 0.5
	loop := float64(SampleRate)/freq - averageDelay
	period := max(int(loop-0.1), 1) // deixa a fração em [0.1, 1.1), onde o passa-tudo é estável
	fraction := loop - float64(period)
	if fraction < 0 {
		fraction = 0
	}
	coef := (1 - fraction) / (1 + fraction)

	buf := make([]float64, period)
	for i := range buf {
		buf[i] = rng.Float64()*2 - 1
	}

	out := make([]float64, numSamples)
	var prevOut, prevAvg, prevTuned float64
	for i := range out {
		pos := i % period
		cur := buf[pos]
		out[i] = cur

		avg := KarplusStrongDecay * 0.5 * (cur + prevOut)
		tuned := coef*avg + prevAvg - coef*prevTuned
		buf[pos] = tuned

		prevOut, prevAvg, prevTuned = cur, avg, tuned
	}
	return out
}

// RenderSequenceKS sintetiza uma sequência de segmentos usando Karplus-Strong em vez da síntese
// aditiva de RenderSequence. Uma corda dedilhada é sempre um novo ataque, então cada segmento dedilha
// suas próprias cordas do zero.
func RenderSequenceKS(segments []Segment) []byte { return renderAlone(segments, addSequenceKS) }

// karplusReleaseMS é o abafamento da corda no fim da nota; cortá-la de repente estalaria.
const karplusReleaseMS = 12

func addSequenceKS(out []float32, segments []Segment, gain float64) {
	// Semente fixa: a mesma música sai sempre igual, e a pontuação pode comparar a gravação com o que
	// tocou.
	rng := rand.New(rand.NewSource(1))
	var cursorMS int64
	for _, seg := range segments {
		if seg.DurationMS <= 0 {
			continue
		}
		start := sampleAt(cursorMS)
		cursorMS += seg.DurationMS
		n := min(sampleAt(cursorMS), len(out)) - start
		if n <= 0 {
			break
		}
		releaseN := min(sampleAt(karplusReleaseMS), n)
		for _, f := range seg.Freqs {
			scale := gain * noteLevel / float64(len(seg.Freqs))
			for i, v := range karplusStrongPluck(rng, f, n) {
				if left := n - i; left < releaseN {
					v *= float64(left) / float64(releaseN)
				}
				out[start+i] += float32(v * scale)
			}
		}
	}
}

// RenderSongKS espelha RenderSong, mas usando RenderSequenceKS (Karplus-Strong) para sintetizar
// tanto a melodia quanto o acompanhamento.
func RenderSongKS(s *songfile.Song) []byte {
	return renderSong(s, addSequenceKS, 1)
}
