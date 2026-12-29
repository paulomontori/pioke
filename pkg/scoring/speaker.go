package scoring

import (
	"math"
	"math/cmplx"
)

// The "only the speakers" detection compares the recording with the audio that was playing. If
// nobody sang, the recording is a filtered version (speakers, room, microphone) of that audio: in
// each frequency band, the energy rises and falls together. A voice adds energy that the audio does
// not explain.
const (
	// speakerDecimate reduces the sample rate before the analysis, which only looks up to
	// speakerMaxHz.
	speakerDecimate = 4
	speakerWindow   = 2048 // ~190ms at 11kHz: tolerates small differences in alignment
	speakerHopMS    = 200
	// Semitone bands between these frequencies.
	speakerMinHz = 110.0
	speakerMaxHz = 3500.0
	// How far the recording can be shifted from the given offset: almost always late, by the time
	// the sound takes to leave the speakers and come back through the microphone.
	speakerMinLagMS = -40
	speakerMaxLagMS = 200
	speakerLagStep  = 40

	// speakerOnlyShare is the explained fraction from which it is concluded that nobody sang. In
	// simulations with the example songs, the speakers alone give 0.97 or more (except for one case
	// with the karplus timbre), and a voice with half their amplitude stays at 0.956 or less.
	//
	// Limitation: in stretches of a few seconds with the guide melody of the additive timbre, a
	// voice that is well in tune is too much like the guide and can be mistaken for it.
	speakerOnlyShare = 0.965
)

// isSpeakerOnly tells whether the recording contains only what the speakers played. playbackPCM is
// the audio played, as 16-bit stereo PCM.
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

// speakerShare estimates what part of the recording, from 0 to 1, is explained by the audio played.
// playback is the same audio in mono, at the same sample rate; offsetMS is the point of the
// recording where it started.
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

// decimate replaces each group of speakerDecimate samples with their average.
func decimate(samples []float64) []float64 {
	out := make([]float64, len(samples)/speakerDecimate)
	for i := range out {
		for _, v := range samples[i*speakerDecimate : (i+1)*speakerDecimate] {
			out[i] += v / speakerDecimate
		}
	}
	return out
}

// explainedShare fits one gain per band, which plays the part of the room's response, and returns
// the fraction of the energy of recorded explained by played.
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

// bandEnergies computes the amplitude per semitone band, in windows every hop samples from start
// on.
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

// fft computes the Fourier transform in the slice itself, whose size must be a power of 2.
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
