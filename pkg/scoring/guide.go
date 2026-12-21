package scoring

import "math"

const (
	// guideMaxCents é o desvio até o qual um frame conta como "exato". O guia sintetizado fica
	// dentro dele o tempo todo; a voz humana oscila bem mais, mesmo muito afinada.
	guideMaxCents = 5
	// guideMinExactRatio é a proporção de frames exatos a partir da qual a gravação é suspeita. Em
	// simulações, o guia passa de 0,90 (o Karplus varia a cada síntese) e uma voz com só 5 cents de
	// vibrato não chega a 0,71.
	guideMinExactRatio = 0.8
	// guideMinFrames evita concluir algo de um trecho curto demais (~0,5s).
	guideMinFrames = 50
)

// looksLikeGuide reconhece uma gravação em que o microfone captou só a melodia guia da caixa de
// som: a afinação é exata demais para uma voz. Não separa o guia de uma voz cantando junto; para
// isso, a saída é cantar com fone ou tocar sem o guia (playback.Options.NoGuide).
func looksLikeGuide(notes []ReferenceNote, frames []Frame, playbackOffsetMS int64) bool {
	// Margem nas bordas da nota: ali a janela de análise mistura duas notas.
	const edgeMS = 40

	exact, total := 0, 0
	for _, n := range notes {
		start := n.StartMS + playbackOffsetMS
		for _, f := range framesInWindow(frames, start+edgeMS, start+n.DurationMS-edgeMS) {
			total++
			if math.Abs(1200*math.Log2(f.FreqHz/n.FreqHz)) <= guideMaxCents {
				exact++
			}
		}
	}
	return total >= guideMinFrames && float64(exact) >= guideMinExactRatio*float64(total)
}
