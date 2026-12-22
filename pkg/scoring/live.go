package scoring

// VoiceMeter reconhece a nota cantada enquanto a música toca. O valor zero está pronto para usar.
type VoiceMeter struct {
	loudest float64 // volume dos trechos mais fortes até agora, que cai devagar
}

// WindowSamples é quantas amostras Hear precisa.
func (*VoiceMeter) WindowSamples(sampleRate int) int {
	return 2 * DefaultAnalysisConfig(sampleRate).maxTau()
}

// Hear analisa as amostras mais recentes do microfone, mono e em [-1, 1]. ok é false se não há voz.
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
