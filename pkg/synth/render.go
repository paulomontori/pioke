package synth

import (
	"encoding/binary"
	"math"
)

// Formato do PCM gerado por este pacote.
const (
	SampleRate     = 44100
	ChannelCount   = 2
	BytesPerSample = 2 // 16-bit
)

// Segment representa um trecho de áudio contínuo: uma nota/acorde sustentado (Freqs não vazio)
// ou um silêncio (Freqs vazio), com duração em milissegundos.
type Segment struct {
	Freqs      []float64
	DurationMS int64
}

// numSamplesOf retorna quantas amostras (por canal) o segmento ocupa.
func numSamplesOf(seg Segment) int {
	return int(float64(SampleRate) * float64(seg.DurationMS) / 1000.0)
}

// pcmSize retorna o tamanho em bytes do PCM estéreo de uma sequência de segmentos.
func pcmSize(segments []Segment) int {
	samples := 0
	for _, seg := range segments {
		samples += max(numSamplesOf(seg), 0)
	}
	return samples * BytesPerSample * ChannelCount
}

// RenderSequence sintetiza uma sequência de segmentos (notas, acordes e silêncios) como um único
// buffer PCM estéreo de 16 bits contínuo — uma única linha/voz por vez (ex: só a melodia, ou só o
// acompanhamento); para tocar vozes simultâneas juntas, renderize cada uma separadamente e some
// com mixTracks.
//
// Sintetizar cada nota isoladamente com sua própria envolvente ADSR completa soa "picotado": mesmo
// quando duas notas são adjacentes (sem silêncio real entre elas), o volume cai quase a zero no fim
// de uma e sobe do zero no início da outra. Aqui o volume só sobe (attack) ao sair do silêncio e só
// desce (release) ao entrar em silêncio; entre notas adjacentes não-silenciosas a fase da onda e o
// nível de volume são preservados, e apenas a frequência muda — produzindo uma transição suave
// (legato) em vez de um novo ataque a cada nota.
//
// Cada nota é síntese aditiva (fundamental + harmônicos com peso decrescente, ver
// HarmonicAmplitudes) em vez de uma senoide pura — timbre mais próximo de uma corda dedilhada do
// que de um bipe eletrônico. A fase do harmônico n é derivada da fase da fundamental (n × phase)
// em vez de um acumulador próprio: matematicamente idêntico a integrar n×f diretamente (sin é
// 2π-periódico, então a redução módulo 2π da fundamental comuta com a multiplicação por n), sem
// custo extra de estado.
func RenderSequence(segments []Segment) []byte {
	buf := make([]byte, 0, pcmSize(segments))

	const attackSec = 0.015
	const releaseSec = 0.030
	const sustainLevel = 0.8

	sampleRateF := float64(SampleRate)
	attackSamples := int(attackSec * sampleRateF)
	releaseSamples := int(releaseSec * sampleRateF)
	nyquist := sampleRateF / 2

	harmonics := HarmonicAmplitudes
	if len(harmonics) == 0 {
		harmonics = []float64{1.0}
	}

	var phases []float64

	for si, seg := range segments {
		numSamples := numSamplesOf(seg)
		if numSamples <= 0 {
			continue
		}

		if len(seg.Freqs) == 0 {
			phases = nil
			buf = append(buf, make([]byte, numSamples*BytesPerSample*ChannelCount)...)
			continue
		}

		steps := make([]float64, len(seg.Freqs))
		for i, f := range seg.Freqs {
			steps[i] = 2 * math.Pi * f / SampleRate
		}
		if len(phases) != len(steps) {
			phases = make([]float64, len(steps))
		}

		// Harmônicos acima do Nyquist (SampleRate/2) dobram (aliasing) em vez de simplesmente
		// não soar — melhor deixar de fora do que distorcer. maxHarmonics[vi] é quantos
		// harmônicos de HarmonicAmplitudes cabem abaixo do Nyquist pra frequência da voz vi;
		// varia por nota (grave cabe todos, aguda cabe menos), sempre ao menos a fundamental.
		maxHarmonics := make([]int, len(seg.Freqs))
		harmonicWeightSum := make([]float64, len(seg.Freqs))
		for i, f := range seg.Freqs {
			limit := len(harmonics)
			if f > 0 {
				if byNyquist := int(nyquist / f); byNyquist < limit {
					limit = byNyquist
				}
			}
			if limit < 1 {
				limit = 1
			}
			maxHarmonics[i] = limit
			var sum float64
			for h := 0; h < limit; h++ {
				sum += harmonics[h]
			}
			if sum <= 0 {
				sum = 1
			}
			harmonicWeightSum[i] = sum
		}

		prevVoiced := si > 0 && len(segments[si-1].Freqs) > 0
		attackWindow := attackSamples
		if prevVoiced {
			attackWindow = 0 // já está soando: só troca a frequência, sem reatacar
		}

		nextVoiced := si+1 < len(segments) && len(segments[si+1].Freqs) > 0
		releaseWindow := releaseSamples
		if nextVoiced {
			releaseWindow = 0 // a próxima nota continua soando: não libera agora
		}

		for i := 0; i < numSamples; i++ {
			var mixed float64
			for vi := range steps {
				var voice float64
				limit := maxHarmonics[vi]
				for h := 0; h < limit; h++ {
					voice += harmonics[h] * math.Sin(float64(h+1)*phases[vi])
				}
				mixed += voice / harmonicWeightSum[vi]

				phases[vi] += steps[vi]
				if phases[vi] >= 2*math.Pi {
					phases[vi] -= 2 * math.Pi
				}
			}
			mixed /= float64(len(steps))

			envelope := sustainLevel
			switch {
			case attackWindow > 0 && i < attackWindow:
				envelope = sustainLevel * float64(i) / float64(attackWindow)
			case releaseWindow > 0 && i >= numSamples-releaseWindow:
				remaining := numSamples - i
				envelope = sustainLevel * float64(remaining) / float64(releaseWindow)
			}

			sampleValue := int16(mixed * envelope * 0.3 * 32767.0)
			buf = binary.LittleEndian.AppendUint16(buf, uint16(sampleValue)) // esquerdo
			buf = binary.LittleEndian.AppendUint16(buf, uint16(sampleValue)) // direito
		}
	}

	return buf
}

// mixTracks soma trilhas PCM estéreo 16-bit amostra a amostra; as mais curtas são completadas com
// silêncio. Se a soma estourar o range de int16, o volume da mixagem inteira é reduzido até caber,
// em vez de cortar os picos, o que soaria como distorção.
func mixTracks(tracks [][]byte) []byte {
	if len(tracks) == 1 {
		return tracks[0]
	}

	size := 0
	for _, t := range tracks {
		size = max(size, len(t))
	}
	sum := make([]int32, size/BytesPerSample)
	for _, t := range tracks {
		for i := range len(t) / BytesPerSample {
			sum[i] += int32(int16(binary.LittleEndian.Uint16(t[i*BytesPerSample:])))
		}
	}

	var peak int32
	for _, v := range sum {
		peak = max(peak, v, -v)
	}
	gain := 1.0
	if peak > math.MaxInt16 {
		gain = math.MaxInt16 / float64(peak)
	}

	out := make([]byte, len(sum)*BytesPerSample)
	for i, v := range sum {
		binary.LittleEndian.PutUint16(out[i*BytesPerSample:], uint16(int16(float64(v)*gain)))
	}
	return out
}
