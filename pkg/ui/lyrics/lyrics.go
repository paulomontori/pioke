// Package lyrics organiza a letra de uma música para as telas: trechos com seus tempos, quebrados em
// linhas que cabem na largura disponível.
package lyrics

import (
	"cmp"
	"slices"
	"strings"

	"pioke/pkg/model"
)

// Span é um trecho de letra (uma sílaba, ou um texto maior quando a música não tem sílabas marcadas) ou
// um marcador como "[INTRO]", com o intervalo em que é cantado.
type Span struct {
	Text    string
	StartMS int64
	EndMS   int64
	Break   model.Break // quebra pedida pela música antes deste trecho
}

// Spans junta letra e marcadores em ordem. O espaço entre palavras é sempre o que já vem no texto; só um
// marcador ganha um espaço depois, para não colar no trecho seguinte.
func Spans(k *model.Karaoke) []Span {
	if k == nil {
		return nil
	}
	spans := make([]Span, 0, len(k.Lyrics)+len(k.Sections))
	for _, s := range k.Lyrics {
		spans = append(spans, Span{s.Text, s.StartMS, s.EndMS(), s.Break})
	}
	for _, s := range k.Sections {
		spans = append(spans, Span{Text: s.Name + " ", StartMS: s.StartMS, EndMS: s.StartMS + s.DurationMS})
	}
	slices.SortStableFunc(spans, func(a, b Span) int { return cmp.Compare(a.StartMS, b.StartMS) })
	return spans
}

// Wrap agrupa spans em linhas de exibição, respeitando as quebras da música e nunca quebrando um span no meio, de modo
// que a largura de cada linha (segundo measure, a largura em pixels de um texto na fonte usada em
// tela) não ultrapasse maxWidth. measure é injetado em vez de medido diretamente com Ebiten pra
// essa função poder ser testada sem um contexto gráfico.
func Wrap(spans []Span, maxWidth float64, measure func(string) float64) [][]Span {
	if len(spans) == 0 {
		return nil
	}

	var lines [][]Span
	var current []Span
	var currentText string

	flush := func() {
		if len(current) > 0 {
			lines = append(lines, current)
			current = nil
			currentText = ""
		}
	}

	for _, sp := range spans {
		if sp.Break != model.NoBreak {
			flush()
		}
		candidate := currentText + sp.Text
		if len(current) > 0 && measure(candidate) > maxWidth {
			flush()
			candidate = sp.Text
		}
		current = append(current, sp)
		currentText = candidate
	}
	flush()

	return lines
}

// Active retorna o índice do último span cujo StartMS <= posMS, ou 0 se a música ainda
// não chegou no primeiro span (ou não houver spans). spans deve estar em ordem cronológica, o que
// Spans já garante (segue a ordem da timeline).
func Active(spans []Span, posMS int64) int {
	idx := 0
	for i, sp := range spans {
		if sp.StartMS <= posMS {
			idx = i
		} else {
			break
		}
	}
	return idx
}

// LineOf retorna em qual linha (índice em lines) o span de índice spanIdx (no fluxo
// original passado a Wrap) caiu.
func LineOf(lines [][]Span, spanIdx int) int {
	count := 0
	for i, line := range lines {
		count += len(line)
		if spanIdx < count {
			return i
		}
	}
	if len(lines) == 0 {
		return 0
	}
	return len(lines) - 1
}

// Text junta os textos de uma linha.
func Text(line []Span) string {
	var b strings.Builder
	for _, sp := range line {
		b.WriteString(sp.Text)
	}
	return b.String()
}
