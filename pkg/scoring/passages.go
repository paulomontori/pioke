package scoring

import "strings"

const (
	// Um trecho junta algumas notas vizinhas, para a pessoa reconhecer pela letra onde foi bem ou
	// mal. Termina no fim de uma palavra depois de passageMinNotes, numa pausa do canto, ou em
	// passageMaxNotes de qualquer jeito.
	passageMinNotes = 5
	passageMaxNotes = 10
	passageGapMS    = 700
	passageLeftover = 3 // menos notas que isto não formam um trecho
)

// Passage é um trecho cantado da música, com a pontuação média das suas notas (0-100; as não
// cantadas valem 0).
type Passage struct {
	StartMS int64
	Lyric   string
	Score   float64
}

// Passages divide as notas do resultado em trechos, na ordem da música.
func (r Result) Passages() []Passage {
	var groups [][]NoteBreakdown
	first := 0
	afterPause := false // o trecho atual começou depois de uma pausa do canto
	for i, nb := range r.Notes {
		count := i - first + 1
		last := i == len(r.Notes)-1
		pause := !last && r.Notes[i+1].StartMS-nb.EndMS() >= passageGapMS
		wordEnd := count >= passageMinNotes && strings.HasSuffix(nb.Lyric, " ")
		if !last && !pause && !wordEnd && count < passageMaxNotes {
			continue
		}
		// Uma ou duas notas que sobraram não dizem muito sozinhas: ficam no trecho anterior.
		if n := len(groups); count < passageLeftover && n > 0 && !afterPause {
			groups[n-1] = r.Notes[first-len(groups[n-1]) : i+1]
		} else {
			groups = append(groups, r.Notes[first:i+1])
		}
		first = i + 1
		afterPause = pause
	}

	passages := make([]Passage, len(groups))
	for i, notes := range groups {
		var lyric strings.Builder
		var sum float64
		for _, nb := range notes {
			lyric.WriteString(nb.Lyric)
			sum += nb.Score
		}
		passages[i] = Passage{
			StartMS: notes[0].StartMS,
			Lyric:   strings.TrimSpace(lyric.String()),
			Score:   sum / float64(len(notes)),
		}
	}
	return passages
}

// BestAndWorst retorna o melhor e o pior trecho. ok é false quando não há dois trechos com
// pontuações diferentes para comparar.
func (r Result) BestAndWorst() (best, worst Passage, ok bool) {
	passages := r.Passages()
	if len(passages) == 0 {
		return Passage{}, Passage{}, false
	}
	best, worst = passages[0], passages[0]
	for _, p := range passages[1:] {
		if p.Score > best.Score {
			best = p
		}
		if p.Score < worst.Score {
			worst = p
		}
	}
	return best, worst, best.Score > worst.Score
}

// Verdict diz o que dá para concluir de uma avaliação.
type Verdict int

const (
	// VerdictOK: a pontuação vale.
	VerdictOK Verdict = iota
	// VerdictNoMelody: a música não tem notas de melodia para comparar.
	VerdictNoMelody
	// VerdictNoVoice: nenhuma voz foi captada.
	VerdictNoVoice
	// VerdictGuideOnly: o microfone parece ter captado só a melodia guia (ver Result.GuideOnly).
	VerdictGuideOnly
)

// Verdict classifica o resultado. Só com VerdictOK a pontuação deve ser mostrada como nota de quem
// cantou.
func (r Result) Verdict() Verdict {
	switch {
	case len(r.Notes) == 0:
		return VerdictNoMelody
	case r.CoverageScore == 0:
		return VerdictNoVoice
	case r.GuideOnly:
		return VerdictGuideOnly
	default:
		return VerdictOK
	}
}
