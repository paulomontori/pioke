package scoring

import "math"

// yinResult is the output of a YIN pitch detection for a single audio frame.
type yinResult struct {
	FreqHz     float64
	Confidence float64 // 0-1: 1 = perfect periodicity, 0 = pure noise
	OK         bool
}

// detectPitchYIN estimates the fundamental frequency of frame with the YIN algorithm (de Cheveigné
// & Kawahara, 2002): normalized difference function + absolute threshold + parabolic interpolation.
// It is robust against wrong octaves compared with simple autocorrelation, which is why YIN is the
// standard choice for detecting the pitch of a singing voice.
//
// frame must have at least 2*maxTau samples: the difference function compares frame[j] with
// frame[j+tau] for tau up to maxTau, so it needs samples beyond the analysis window (maxTau =
// sampleRate/minFreqHz) to "look ahead".
func detectPitchYIN(frame []float64, sampleRate int, minFreqHz, maxFreqHz, threshold float64) yinResult {
	maxTau := int(float64(sampleRate) / minFreqHz)
	minTau := max(int(float64(sampleRate)/maxFreqHz), 1)
	if maxTau < minTau+1 || len(frame) < 2*maxTau {
		return yinResult{}
	}

	// Step 1: difference function d(tau) = sum_j (frame[j] - frame[j+tau])^2, for j at the start of
	// the window (size maxTau).
	diff := make([]float64, maxTau)
	for tau := 1; tau < maxTau; tau++ {
		var sum float64
		for j := range maxTau {
			d := frame[j] - frame[j+tau]
			sum += d * d
		}
		diff[tau] = sum
	}

	// Step 2: cumulative mean normalized difference function (CMNDF). cmndf[0] is fixed at 1 by
	// convention (never chosen as tau).
	cmndf := make([]float64, maxTau)
	cmndf[0] = 1
	var runningSum float64
	for tau := 1; tau < maxTau; tau++ {
		runningSum += diff[tau]
		if runningSum == 0 {
			cmndf[tau] = 1
		} else {
			cmndf[tau] = diff[tau] * float64(tau) / runningSum
		}
	}

	// Step 3: absolute threshold, the first local minimum below the threshold, within the valid
	// range of tau [minTau, maxTau). Without this, the algorithm would tend to choose very small
	// tau values (spurious high frequencies) that also produce a low cmndf.
	bestTau := -1
	for tau := minTau; tau < maxTau-1; tau++ {
		if cmndf[tau] < threshold {
			for tau+1 < maxTau-1 && cmndf[tau+1] < cmndf[tau] {
				tau++
			}
			bestTau = tau
			break
		}
	}

	// No tau crossed the threshold: use the global minimum as a fallback estimate, with lower
	// confidence (the caller decides, through the voicing gate, whether to accept this sample).
	if bestTau < 0 {
		minVal := math.Inf(1)
		for tau := minTau; tau < maxTau; tau++ {
			if cmndf[tau] < minVal {
				minVal = cmndf[tau]
				bestTau = tau
			}
		}
	}
	if bestTau < minTau || bestTau >= maxTau-1 || bestTau <= 0 {
		return yinResult{}
	}

	// Step 4: parabolic interpolation around bestTau to refine the period estimate beyond the
	// resolution of one sample.
	tauRefined := parabolicInterpolate(cmndf, bestTau)
	if tauRefined <= 0 {
		return yinResult{}
	}

	freq := float64(sampleRate) / tauRefined
	confidence := 1 - cmndf[bestTau]
	if confidence < 0 {
		confidence = 0
	}

	if freq < minFreqHz || freq > maxFreqHz {
		return yinResult{}
	}

	return yinResult{FreqHz: freq, Confidence: confidence, OK: true}
}

// parabolicInterpolate fits a parabola through (tau-1, tau, tau+1) in cmndf and returns the
// (fractional) tau of the vertex, which refines the period estimate beyond the resolution of one
// sample.
func parabolicInterpolate(cmndf []float64, tau int) float64 {
	if tau <= 0 || tau+1 >= len(cmndf) {
		return float64(tau)
	}
	s0, s1, s2 := cmndf[tau-1], cmndf[tau], cmndf[tau+1]
	denom := s0 + s2 - 2*s1
	if denom == 0 {
		return float64(tau)
	}
	offset := 0.5 * (s0 - s2) / denom
	return float64(tau) + offset
}
