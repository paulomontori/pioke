package synth

import "math"

// waveTableSize is the resolution of one cycle of the wave. With linear interpolation, the error is
// far below 16-bit noise.
const waveTableSize = 2048

// waveTable is a ready-made cycle of a wave: reading from it is several times faster than adding
// sines for each sample, which matters in scores with many voices on a Raspberry Pi.
type waveTable [waveTableSize + 1]float32 // the last position repeats the first, for interpolation

// at returns the value of the wave at the given phase, in cycles (0 <= phase < 1).
func (t *waveTable) at(phase float64) float32 {
	x := phase * waveTableSize
	i := int(x)
	frac := float32(x - float64(i))
	return t[i] + (t[i+1]-t[i])*frac
}

// waveTables keeps one table per number of harmonics: tables[k] has k+1.
type waveTables []*waveTable

// buildWaveTables adds the harmonics with the given weights, normalizing by the sum of the weights
// so that the amplitude never goes over 1.
func buildWaveTables(harmonics []float64) waveTables {
	if len(harmonics) == 0 {
		harmonics = []float64{1}
	}
	tables := make(waveTables, len(harmonics))
	for k := range tables {
		var weight float64
		for _, h := range harmonics[:k+1] {
			weight += h
		}
		if weight <= 0 {
			weight = 1
		}
		tables[k] = new(waveTable)
		for i := range tables[k] {
			phase := 2 * math.Pi * float64(i) / waveTableSize
			var sum float64
			for h, amplitude := range harmonics[:k+1] {
				sum += amplitude * math.Sin(float64(h+1)*phase)
			}
			tables[k][i] = float32(sum / weight)
		}
	}
	return tables
}

// forFrequency picks the table with only the harmonics that fit below Nyquist: those above would
// come back as wrong frequencies (aliasing).
func (t waveTables) forFrequency(freq float64) *waveTable {
	count := len(t)
	if freq > 0 {
		count = min(count, int(SampleRate/2/freq))
	}
	return t[max(count, 1)-1]
}
