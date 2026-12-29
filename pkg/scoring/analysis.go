package scoring

import (
	"math"
	"runtime"
	"slices"
	"sync"
)

// Frame is the result of the pitch analysis of a small time window of the recording.
type Frame struct {
	TimeMS     int64   // start time of the frame, relative to the start of the recording (the whole WAV)
	FreqHz     float64 // estimated frequency; only meaningful when Voiced is true
	Confidence float64 // YIN confidence (0-1)
	RMS        float64 // RMS energy of the frame (normalized amplitude -1..1)
	Voiced     bool    // passed the voicing gate (energy + YIN confidence)
}

// AnalysisConfig controls the pitch analysis window and the voicing gate. DefaultAnalysisConfig
// covers the range of a singing voice; the fields exist to allow fine tuning (tests, other audio
// sources) without touching the algorithm.
type AnalysisConfig struct {
	SampleRate int

	// HopSize: step between successive frames, in samples. It controls the time resolution of the
	// analysis (e.g. onset detection).
	HopSize int
	// MinFreqHz/MaxFreqHz: range of fundamental frequencies accepted by YIN. It also determines the
	// size of the analysis window (longer frames for lower frequencies).
	MinFreqHz float64
	MaxFreqHz float64
	// YINThreshold: absolute threshold of the YIN algorithm (see detectPitchYIN). The lower it is,
	// the more it demands of the signal's periodicity.
	YINThreshold float64

	// MinRMS: minimum energy for a frame to be a candidate for voiced, which discards pure silence
	// even before running YIN. With a low-volume microphone the minimum goes down too, to as low as
	// QuietMinRMS (see minRMSFor).
	MinRMS      float64
	QuietMinRMS float64
	// MinConfidence: minimum YIN confidence for the frame to be considered voiced, which discards
	// non-periodic noise (breathing, consonants) that got past the energy gate.
	MinConfidence float64
}

// DefaultAnalysisConfig returns parameters calibrated for a singing voice (fundamental between
// 70Hz, a low male voice with some margin, and 1000Hz, a high voice/falsetto with some margin).
func DefaultAnalysisConfig(sampleRate int) AnalysisConfig {
	return AnalysisConfig{
		SampleRate:    sampleRate,
		HopSize:       sampleRate / 100, // ~10ms: enough resolution even for the rhythm tolerance of the hard level (±80ms)
		MinFreqHz:     70,
		MaxFreqHz:     1000,
		YINThreshold:  0.15,
		MinRMS:        0.01,
		QuietMinRMS:   0.0015,
		MinConfidence: 0.6,
	}
}

// maxTau is the longest period (in samples) that the detector has to cover, given MinFreqHz.
func (c AnalysisConfig) maxTau() int {
	return int(float64(c.SampleRate) / c.MinFreqHz)
}

// minRMSFor adapts the minimum energy to the volume of the recording: each microphone picks up at
// its own volume, and a fixed limit discarded the whole voice of those with a quieter one.
func (c AnalysisConfig) minRMSFor(samples []float64, windowSize int) float64 {
	var levels []float64
	for start := 0; start+windowSize <= len(samples); start += windowSize {
		levels = append(levels, rmsOf(samples[start:start+windowSize]))
	}
	if len(levels) == 0 {
		return c.MinRMS
	}
	slices.Sort(levels)
	loud := levels[len(levels)*9/10] // the volume of the loudest parts, without being guided by a click
	return c.gate(loud)
}

// gate is the minimum energy for a voice whose loudest parts have the volume loud.
func (c AnalysisConfig) gate(loud float64) float64 {
	const relative = 0.15 // about 16 dB below them
	return min(max(loud*relative, c.QuietMinRMS), c.MinRMS)
}

// AnalyzePCM runs the pitch analysis + voicing gate over a mono PCM recording, with samples
// normalized to [-1, 1], producing one Frame every HopSize samples.
func AnalyzePCM(samples []float64, cfg AnalysisConfig) []Frame {
	maxTau := cfg.maxTau()
	windowSize := maxTau // size of the "current" window; YIN also looks maxTau samples ahead
	needed := 2 * maxTau
	if cfg.HopSize <= 0 || len(samples) < needed {
		return nil
	}

	cfg.MinRMS = cfg.minRMSFor(samples, windowSize)

	// Each frame is independent of the others, so the analysis is split among the cores: it is the
	// heaviest part of the scoring, and the person waits for it at the end of the song.
	frames := make([]Frame, (len(samples)-needed)/cfg.HopSize+1)
	workers := min(runtime.GOMAXPROCS(0), len(frames))
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			for i := w; i < len(frames); i += workers {
				start := i * cfg.HopSize
				frames[i] = analyzeFrame(samples[start:start+needed], windowSize, start, cfg)
			}
		})
	}
	wg.Wait()
	return frames
}

// analyzeFrame analyzes one frame. samples starts at sample start of the recording; the RMS only
// takes the first windowSize samples, and YIN also looks at the following ones.
func analyzeFrame(samples []float64, windowSize, start int, cfg AnalysisConfig) Frame {
	frame := Frame{
		TimeMS: int64(start) * 1000 / int64(cfg.SampleRate),
		RMS:    rmsOf(samples[:windowSize]),
	}
	if frame.RMS < cfg.MinRMS {
		return frame
	}
	yr := detectPitchYIN(samples, cfg.SampleRate, cfg.MinFreqHz, cfg.MaxFreqHz, cfg.YINThreshold)
	if yr.OK {
		frame.FreqHz = yr.FreqHz
		frame.Confidence = yr.Confidence
		frame.Voiced = yr.Confidence >= cfg.MinConfidence
	}
	return frame
}

func rmsOf(window []float64) float64 {
	if len(window) == 0 {
		return 0
	}
	var sum float64
	for _, s := range window {
		sum += s * s
	}
	return math.Sqrt(sum / float64(len(window)))
}

// DecodePCM16Mono converts 16-bit little-endian mono PCM (the format recorded by audio.MicRecorder
// and read back by audio.ReadWAV) into float64 samples normalized to [-1, 1].
func DecodePCM16Mono(pcm []byte) []float64 {
	n := len(pcm) / 2
	out := make([]float64, n)
	for i := range n {
		v := int16(uint16(pcm[2*i]) | uint16(pcm[2*i+1])<<8)
		out[i] = float64(v) / 32768.0
	}
	return out
}
