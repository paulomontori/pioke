package synth

import (
	"math"
	"slices"
	"sync"
)

const (
	// targetLoudness is the average volume (RMS) of the parts with sound, relative to the maximum: about -16 dB.
	targetLoudness = 0.16
	// maxBoost limits how far the song may go over the peak, so that the limiter does not flatten the dynamics.
	maxBoost = 2.8 // 9 dB

	loudnessWindows  = 16
	loudnessWindowMS = 900
	loudnessBlockMS  = 300
)

// songGain decides the volume of the song, so that all of them have a similar average volume, whatever
// the SoundFont. By the peak alone, a single loud hit would make the whole song quiet; whatever goes over
// the maximum is left to the limiter.
func songGain(peak, loudness float64) float64 {
	if peak <= 0 {
		return 1 // the estimated parts may be silent, and then the limiter takes care of the rest
	}
	gain := realPeak * peakEstimateBias / peak
	if loudness > 0 {
		gain = min(targetLoudness/loudness, gain*maxBoost)
	}
	return gain
}

// estimateLoudness predicts the average volume of the song without generating all of it, from parts
// spread from start to end.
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

// blockPowers returns the average power of each block of sound.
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

// gatedLoudness is the RMS of the blocks with sound. Silences and passages much quieter than the rest are
// left out, so that they do not make the song seem quieter than it is.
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
