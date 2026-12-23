package synth

import (
	"fmt"
	"log"
	"slices"

	"pioke/pkg/songfile"
)

// Timbre seleciona qual motor de síntese RenderSongWithTimbre usa pra uma música.
type Timbre string

const (
	// TimbreReal toca amostras de instrumentos gravados (ver pkg/soundfont), com percussão e a
	// dinâmica da partitura. É o timbre padrão.
	TimbreReal Timbre = "real"
	// TimbreAdditive é a síntese aditiva (fundamental + harmônicos, ver HarmonicAmplitudes): mais leve
	// para aparelhos modestos.
	TimbreAdditive Timbre = "additive"
	// TimbreKarplus é Karplus-Strong (corda dedilhada) — cada nota dedilha sua própria corda do
	// zero, sem herdar fase da nota anterior.
	TimbreKarplus Timbre = "karplus"
)

// Timbres lista os valores válidos de Timbre, na ordem em que devem aparecer em UI/ajuda de CLI.
var Timbres = []Timbre{TimbreReal, TimbreAdditive, TimbreKarplus}

// ParseTimbre converte uma string (ex: vinda de flag de linha de comando) em Timbre, com
// TimbreReal como padrão quando vazia. Retorna erro se o valor não for reconhecido.
func ParseTimbre(s string) (Timbre, error) {
	if s == "" {
		return TimbreReal, nil
	}
	t := Timbre(s)
	if slices.Contains(Timbres, t) {
		return t, nil
	}
	return "", fmt.Errorf("timbre desconhecido: %q (opções: %v)", s, Timbres)
}

// RenderSongWithTimbre sintetiza a música inteira (melodia + acompanhamento) com o timbre escolhido.
func RenderSongWithTimbre(s *songfile.Song, timbre Timbre) []byte { return RenderSongMix(s, timbre, 1) }

// RenderSongMix é RenderSongWithTimbre com o volume da melodia guia, de 0 a 1; o acompanhamento não muda.
func RenderSongMix(s *songfile.Song, timbre Timbre, guideGain float64) []byte {
	switch timbre {
	case TimbreReal:
		pcm, err := renderRealMix(s, guideGain)
		if err == nil {
			return pcm
		}
		log.Printf("timbre %s indisponível, usando %s: %v", TimbreReal, TimbreAdditive, err)
	case TimbreKarplus:
		return renderSong(s, addSequenceKS, guideGain)
	}
	return renderSong(s, addSequence, guideGain)
}

// HarmonicAmplitudes define o timbre aditivo usado por RenderSequence: cada elemento é o peso
// (amplitude relativa) do harmônico correspondente à sua posição — índice 0 é a fundamental
// (1×f), índice 1 é o 2º harmônico (2×f), índice 2 o 3º (3×f), e assim por diante. O número de
// harmônicos é simplesmente o tamanho do slice.
//
// Os valores abaixo aproximam o timbre de uma corda dedilhada (violão/cavaco): harmônicos graves
// fortes e decaindo progressivamente, em vez da fundamental pura (que soa como um bipe
// eletrônico). Não precisam somar 1 nem seguir nenhuma fórmula em particular — RenderSequence
// normaliza cada nota pela soma dos pesos realmente audíveis, então a amplitude final nunca
// estoura, seja qual for a combinação escolhida aqui.
//
// Pra ajustar o timbre, edite este slice diretamente:
//   - Menos harmônicos (ex: só 2-3) ou decaimento mais rápido => som mais "redondo"/apagado,
//     mais perto de uma fundamental pura.
//   - Mais harmônicos ou decaimento mais lento => som mais brilhante/metálico.
//   - Zerar harmônicos pares/ímpares específicos muda o caráter do timbre (ex: só ímpares lembra
//     mais um clarinete; a série completa lembra mais uma corda).
var HarmonicAmplitudes = []float64{1.0, 0.55, 0.3, 0.18, 0.1, 0.05}
