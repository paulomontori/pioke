package synth

import (
	"math/rand"

	"pioke/pkg/model"
)

// KarplusStrongDecay controls how fast the string "dies" after being plucked: closer to 1.0 = a
// livelier string that rings longer; closer to 0.9 = more muted/shorter. Useful range:
// ~0.990-0.999.
var KarplusStrongDecay = 0.996

// karplusStrongPluck synthesizes numSamples of a string plucked at frequency freq with
// Karplus-Strong: a delay line as long as one period of the wave, started with noise (the
// excitation of the pluck) and fed back through a moving average with decay. The average's low-pass
// filter smooths the noise on each pass through the line. The result is a bright/percussive attack
// that decays to a rounder tone, like a real plucked string, without a hand-drawn ADSR envelope.
func karplusStrongPluck(rng *rand.Rand, freq float64, numSamples int) []float64 {
	if freq <= 0 || numSamples <= 0 {
		return nil
	}

	// A full pass through the string has to last exactly SampleRate/freq samples, which is almost
	// never a whole number. The total delay is the sum of three parts: the delay line (whole), the
	// moving average (half a sample) and an all-pass filter that makes up the fraction. Without it
	// the note is off key, the more so the higher it is.
	const averageDelay = 0.5
	loop := float64(SampleRate)/freq - averageDelay
	period := max(int(loop-0.1), 1) // leaves the fraction in [0.1, 1.1), where the all-pass is stable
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

// RenderSequenceKS synthesizes a sequence of segments with Karplus-Strong instead of the additive
// synthesis of RenderSequence. A plucked string is always a new attack, so each segment plucks its
// own strings from scratch.
func RenderSequenceKS(segments []Segment) []byte { return renderAlone(segments, addSequenceKS) }

// karplusReleaseMS is the muting of the string at the end of the note; cutting it suddenly would
// click.
const karplusReleaseMS = 12

func addSequenceKS(out []float32, segments []Segment, gain float64) {
	// Fixed seed: the same song always comes out the same, and the scoring can compare the
	// recording with what played.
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

// RenderSongKS mirrors RenderSong, but uses RenderSequenceKS (Karplus-Strong) to synthesize both
// the melody and the accompaniment.
func RenderSongKS(s *model.Karaoke) []byte {
	return renderSong(s, addSequenceKS, 1)
}
