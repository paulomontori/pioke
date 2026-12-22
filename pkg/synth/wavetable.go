package synth

import "math"

// waveTableSize é a resolução de um ciclo da onda. Com interpolação linear, o erro fica muito abaixo
// do ruído de 16 bits.
const waveTableSize = 2048

// waveTable é um ciclo pronto de uma onda: ler dela é várias vezes mais rápido que somar senos a cada
// amostra, o que pesa em partituras com muitas vozes num Raspberry Pi.
type waveTable [waveTableSize + 1]float32 // a última posição repete a primeira, para interpolar

// at retorna o valor da onda na fase informada, em ciclos (0 <= phase < 1).
func (t *waveTable) at(phase float64) float32 {
	x := phase * waveTableSize
	i := int(x)
	frac := float32(x - float64(i))
	return t[i] + (t[i+1]-t[i])*frac
}

// waveTables guarda uma tabela por quantidade de harmônicos: tables[k] tem k+1.
type waveTables []*waveTable

// buildWaveTables soma os harmônicos com os pesos informados, normalizando pela soma dos pesos para
// a amplitude nunca passar de 1.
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

// forFrequency escolhe a tabela só com os harmônicos que cabem abaixo de Nyquist: os de cima
// voltariam como frequências erradas (aliasing).
func (t waveTables) forFrequency(freq float64) *waveTable {
	count := len(t)
	if freq > 0 {
		count = min(count, int(SampleRate/2/freq))
	}
	return t[max(count, 1)-1]
}
