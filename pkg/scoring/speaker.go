package scoring

import (
	"math"
	"math/cmplx"
)

// A detecção de "só a caixa de som" compara a gravação com o áudio que estava tocando. Se ninguém
// cantou, a gravação é uma versão filtrada (caixa, sala, microfone) desse áudio: em cada faixa de
// frequência, a energia sobe e desce junto. Uma voz acrescenta energia que o áudio não explica.
const (
	// speakerDecimate reduz a taxa de amostragem antes da análise, que só olha até speakerMaxHz.
	speakerDecimate = 4
	speakerWindow   = 2048 // ~190ms a 11kHz: tolera pequenas diferenças de alinhamento
	speakerHopMS    = 200
	// Faixas de meio tom entre estas frequências.
	speakerMinHz = 110.0
	speakerMaxHz = 3500.0
	// Quanto a gravação pode estar deslocada em relação ao offset informado: quase sempre atrasada,
	// pelo tempo que o som leva para sair da caixa e voltar pelo microfone.
	speakerMinLagMS = -40
	speakerMaxLagMS = 200
	speakerLagStep  = 40

	// speakerOnlyShare é a fração explicada a partir da qual se conclui que ninguém cantou. Em
	// simulações com as músicas de exemplo, só a caixa de som dá 0,97 ou mais (exceto um caso com o
	// timbre karplus), e uma voz com metade da amplitude dela fica em 0,956 ou menos.
	//
	// Limitação: em trechos de poucos segundos com a melodia guia do timbre additive, uma voz bem
	// afinada se parece demais com o guia e pode ser confundida com ele.
	speakerOnlyShare = 0.965
)

// isSpeakerOnly informa se a gravação contém só o que a caixa de som tocou. playbackPCM é o áudio
// tocado, em PCM estéreo de 16 bits.
func isSpeakerOnly(recording []float64, playbackPCM []byte, sampleRate int, offsetMS int64) bool {
	if len(playbackPCM) == 0 {
		return false
	}
	stereo := DecodePCM16Mono(playbackPCM)
	mono := make([]float64, len(stereo)/2)
	for i := range mono {
		mono[i] = (stereo[2*i] + stereo[2*i+1]) / 2
	}
	return speakerShare(recording, mono, sampleRate, offsetMS) >= speakerOnlyShare
}

// speakerShare estima que parte da gravação, de 0 a 1, é explicada pelo áudio tocado. playback é o
// mesmo áudio em mono, com a mesma taxa de amostragem; offsetMS é o ponto da gravação em que ele
// começou.
func speakerShare(recording, playback []float64, sampleRate int, offsetMS int64) float64 {
	recording, playback = decimate(recording), decimate(playback)
	sampleRate /= speakerDecimate
	hop := sampleRate * speakerHopMS / 1000
	reference := bandEnergies(playback, sampleRate, 0, hop)
	best := 0.0
	for lag := speakerMinLagMS; lag <= speakerMaxLagMS; lag += speakerLagStep {
		start := int((offsetMS + int64(lag)) * int64(sampleRate) / 1000)
		best = max(best, explainedShare(bandEnergies(recording, sampleRate, start, hop), reference))
	}
	return best
}

// decimate troca cada grupo de speakerDecimate amostras pela média delas.
func decimate(samples []float64) []float64 {
	out := make([]float64, len(samples)/speakerDecimate)
	for i := range out {
		for _, v := range samples[i*speakerDecimate : (i+1)*speakerDecimate] {
			out[i] += v / speakerDecimate
		}
	}
	return out
}

// explainedShare ajusta um ganho por faixa, que faz o papel da resposta da sala, e retorna a fração da
// energia de recorded explicada por played.
func explainedShare(recorded, played [][]float64) float64 {
	frames := min(len(recorded), len(played))
	if frames == 0 {
		return 0
	}
	var total, residual float64
	for b := range recorded[0] {
		var rp, pp float64
		for t := range frames {
			rp += recorded[t][b] * played[t][b]
			pp += played[t][b] * played[t][b]
		}
		gain := 0.0
		if pp > 0 {
			gain = rp / pp
		}
		for t := range frames {
			d := recorded[t][b] - gain*played[t][b]
			total += recorded[t][b] * recorded[t][b]
			residual += d * d
		}
	}
	if total == 0 {
		return 0
	}
	return 1 - residual/total
}

// bandEnergies calcula a amplitude por faixa de meio tom, em janelas a cada hop amostras a partir de
// start.
func bandEnergies(samples []float64, sampleRate, start, hop int) [][]float64 {
	bands := int(math.Ceil(12 * math.Log2(speakerMaxHz/speakerMinHz)))
	bandOf := make([]int, speakerWindow/2)
	for k := range bandOf {
		bandOf[k] = -1
		if hz := float64(k) * float64(sampleRate) / speakerWindow; hz >= speakerMinHz && hz < speakerMaxHz {
			bandOf[k] = min(int(12*math.Log2(hz/speakerMinHz)), bands-1)
		}
	}

	var out [][]float64
	buf := make([]complex128, speakerWindow)
	for ; start+speakerWindow <= len(samples); start += hop {
		energy := make([]float64, bands)
		out = append(out, energy)
		if start < 0 {
			continue
		}
		for i := range buf {
			w := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/speakerWindow)
			buf[i] = complex(samples[start+i]*w, 0)
		}
		fft(buf)
		for k, b := range bandOf {
			if b >= 0 {
				energy[b] += real(buf[k])*real(buf[k]) + imag(buf[k])*imag(buf[k])
			}
		}
		for b := range energy {
			energy[b] = math.Sqrt(energy[b])
		}
	}
	return out
}

// fft calcula a transformada de Fourier no próprio slice, cujo tamanho precisa ser potência de 2.
func fft(x []complex128) {
	n := len(x)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		step := cmplx.Rect(1, -2*math.Pi/float64(size))
		for start := 0; start < n; start += size {
			w := complex(1, 0)
			for k := range size / 2 {
				a, b := x[start+k], x[start+k+size/2]*w
				x[start+k], x[start+k+size/2] = a+b, a-b
				w *= step
			}
		}
	}
}
