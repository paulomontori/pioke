// Package lyrics arranges a song's lyrics for the screens: pieces with their times, broken into
// lines that fit the available width.
package lyrics

import (
	"cmp"
	"slices"
	"strings"

	"pioke/pkg/model"
)

// Span is a piece of the lyrics (a syllable, or a longer text when the song has no marked
// syllables) or a marker such as "[INTRO]", with the interval in which it is sung.
type Span struct {
	Text    string
	StartMS int64
	EndMS   int64
	Break   model.Break // break asked for by the song before this piece
}

// Spans joins lyrics and markers in order. The space between words is always the one already in the
// text; only a marker gets a space after it, so as not to stick to the next piece.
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

// Wrap groups spans into display lines, respecting the song's breaks and never breaking in the
// middle of a span, so that the width of each line (according to measure, the width in pixels of a
// text in the on-screen font) does not exceed maxWidth. measure is injected instead of measured
// directly with Ebiten so that this function can be tested without a graphics context.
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

// Active returns the index of the last span whose StartMS <= posMS, or 0 if the song has not
// reached the first span yet (or there are no spans). spans must be in chronological order, which
// Spans already guarantees.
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

// LineOf returns which line (index in lines) the span with index spanIdx (in the original sequence
// given to Wrap) fell in.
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

// Text joins the texts of a line.
func Text(line []Span) string {
	var b strings.Builder
	for _, sp := range line {
		b.WriteString(sp.Text)
	}
	return b.String()
}
