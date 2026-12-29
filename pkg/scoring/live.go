package scoring

// VoiceMeter recognizes the note being sung while the song plays. The zero value is ready to use.
type VoiceMeter struct {
	loudest float64 // volume of the loudest parts so far, which falls slowly
}

// WindowSamples is how many samples Hear needs.
func (*VoiceMeter) WindowSamples(sampleRate int) int {
	return 2 * DefaultAnalysisConfig(sampleRate).maxTau()
}

// Hear analyzes the most recent microphone samples, mono and in [-1, 1]. ok is false if there is no
// voice.
func (m *VoiceMeter) Hear(samples []float64, sampleRate int) (freqHz float64, ok bool) {
	cfg := DefaultAnalysisConfig(sampleRate)
	n := m.WindowSamples(sampleRate)
	if len(samples) < n {
		return 0, false
	}
	samples = samples[len(samples)-n:]
	m.loudest = max(m.loudest*0.995, rmsOf(samples[:n/2]))
	cfg.MinRMS = cfg.gate(m.loudest)
	f := analyzeFrame(samples, n/2, 0, cfg)
	return f.FreqHz, f.Voiced
}
