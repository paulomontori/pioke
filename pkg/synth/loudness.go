package synth

import (
	"math"
	"slices"
	"sync"
)

const (
	// targetLoudness é o volume médio (RMS) dos trechos com som, em relação ao máximo: cerca de -16 dB.
	targetLoudness = 0.16
	// maxBoost limita quanto a música pode passar do pico, para o limitador não achatar a dinâmica.
	maxBoost = 2.8 // 9 dB

	loudnessWindows  = 16
	loudnessWindowMS = 900
	loudnessBlockMS  = 300
)

// songGain decide o volume da música, para todas ficarem com um volume médio parecido, seja qual for o
// SoundFont. Só pelo pico, um único ataque forte deixaria a música inteira baixa; o que passar do máximo fica
// com o limitador.
func songGain(peak, loudness float64) float64 {
	if peak <= 0 {
		return 1 // os trechos estimados podem ser mudos, e aí o limitador cuida do resto
	}
	gain := realPeak * peakEstimateBias / peak
	if loudness > 0 {
		gain = min(targetLoudness/loudness, gain*maxBoost)
	}
	return gain
}

// estimateLoudness prevê o volume médio da música sem gerá-la inteira, por trechos espalhados do começo ao fim.
func (p *realPlan) estimateLoudness() (float64, error) {
	count := int(min(p.endMS/loudnessWindowMS+1, loudnessWindows))
	powers := make([][]float64, count)
	errs := make([]error, count)
	var wg sync.WaitGroup
	for i := range count {
		at := max(p.endMS-loudnessWindowMS, 0) * int64(i) / int64(max(count-1, 1))
		wg.Go(func() {
			left, right, err := p.excerpt(at, loudnessWindowMS)
			powers[i], errs[i] = blockPowers(left, right), err
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return 0, err
		}
	}
	return gatedLoudness(slices.Concat(powers...)), nil
}

// blockPowers retorna a potência média de cada bloco de som.
func blockPowers(left, right []float32) []float64 {
	size := sampleAt(loudnessBlockMS)
	var powers []float64
	for start := 0; start < len(left); start += size {
		end := min(start+size, len(left))
		sum := 0.0
		for i := start; i < end; i++ {
			l, r := float64(left[i]), float64(right[i])
			sum += l*l + r*r
		}
		powers = append(powers, sum/float64(2*(end-start)))
	}
	return powers
}

// gatedLoudness é o RMS dos blocos com som. Silêncios e passagens bem mais baixas que o resto ficam de fora,
// para não fazerem a música parecer mais baixa do que é.
func gatedLoudness(powers []float64) float64 {
	gate := mean(powers) / 10
	return math.Sqrt(mean(slices.DeleteFunc(powers, func(v float64) bool { return v < gate })))
}

func mean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}
