package lyrics

import (
	"reflect"
	"testing"

	"pioke/pkg/model"
	"pioke/pkg/parser"
	"pioke/pkg/songfile"
)

func TestSpansExpandsSyllables(t *testing.T) {
	s := parser.FromSong(&songfile.Song{
		Timeline: []songfile.TimelineEvent{
			{
				TimeMS: 1000,
				Lyric:  "Parabéns pra você",
				Syllables: []songfile.Syllable{
					{Text: "Pa", OffsetMS: 0, DurationMS: 300},
					{Text: "ra", OffsetMS: 300, DurationMS: 300},
					{Text: "béns ", OffsetMS: 600, DurationMS: 600},
				},
			},
		},
	})

	got := Spans(s)
	want := []Span{
		{Text: "Pa", StartMS: 1000, EndMS: 1300},
		{Text: "ra", StartMS: 1300, EndMS: 1600},
		{Text: "béns ", StartMS: 1600, EndMS: 2200},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// Spans never makes up a space between events: it only trusts what is already in the text (see the
// comment on Spans). Files from MusicXML cut syllables at bar lines, which sometimes fall in the
// middle of a word (then no space may be added) and sometimes at the end of a phrase (then the
// parser itself, pkg/parser/musicxml.go, puts the space in the syllable's text). Only the parser
// has the information (<syllabic>) to know which of the two it is.
func TestSpansNeverInsertsSpaceAtEventBoundary(t *testing.T) {
	s := parser.FromSong(&songfile.Song{
		Timeline: []songfile.TimelineEvent{
			{
				TimeMS: 0,
				Syllables: []songfile.Syllable{
					{Text: "vo", OffsetMS: 0, DurationMS: 600},
					{Text: "cê", OffsetMS: 600, DurationMS: 1200}, // no space: goes on in the next event
				},
			},
			{
				TimeMS: 3600,
				Syllables: []songfile.Syllable{
					{Text: "nes", OffsetMS: 0, DurationMS: 300}, // middle of a word: "vocênes", no space
				},
			},
		},
	})

	got := Spans(s)
	if full := Text(got); full != "vocênes" {
		t.Fatalf("want them joined without a space ('vocênes'), got %q", full)
	}
}

// When the syllable's text already brings the space (as the MusicXML parser guarantees at the start
// of a phrase, and as the hand-written YAML/JSON files do), that space must appear normally in the
// joined text.
func TestSpansRespectsEmbeddedSpace(t *testing.T) {
	s := parser.FromSong(&songfile.Song{
		Timeline: []songfile.TimelineEvent{
			{
				TimeMS: 0,
				Syllables: []songfile.Syllable{
					{Text: "vo", OffsetMS: 0, DurationMS: 600},
					{Text: "cê ", OffsetMS: 600, DurationMS: 1200}, // space already included: end of a phrase
				},
			},
			{
				TimeMS: 3600,
				Syllables: []songfile.Syllable{
					{Text: "Nes", OffsetMS: 0, DurationMS: 300},
				},
			},
		},
	})

	got := Spans(s)
	if full := Text(got); full != "você Nes" {
		t.Fatalf("want the included space kept ('você Nes'), got %q", full)
	}
}

func TestSpansMergesRepeatedSectionMarkers(t *testing.T) {
	s := parser.FromSong(&songfile.Song{
		Timeline: []songfile.TimelineEvent{
			{TimeMS: 0, DurationMS: 297, Lyric: "[INTRO]"},
			{TimeMS: 297, DurationMS: 297, Lyric: "[INTRO]"},
			{TimeMS: 594, DurationMS: 297, Lyric: "[INTRO]"},
			{TimeMS: 891, DurationMS: 297, Lyric: "Quan"},
			{TimeMS: 1188, Lyric: "do "},
		},
	})

	got := Spans(s)

	full := Text(got)
	if full != "[INTRO] Quando " {
		t.Fatalf("want repeated markers merged into one, apart from the lyrics ('[INTRO] Quando '), got %q", full)
	}
	if len(got) != 3 {
		t.Fatalf("want 3 spans (merged [INTRO] + Quan + do ), got %d: %+v", len(got), got)
	}
	if got[0].StartMS != 0 || got[0].EndMS != 891 {
		t.Errorf("want the merged marker to cover 0..891ms (from the first to the last repeated event), got %+v", got[0])
	}
}

func TestSpansFallsBackToWholeEvent(t *testing.T) {
	s := parser.FromSong(&songfile.Song{
		Timeline: []songfile.TimelineEvent{
			{TimeMS: 297, DurationMS: 297, Lyric: "Quan"},
			{TimeMS: 594, Lyric: "no duration"}, // DurationMS <= 0 -> fallback
			{TimeMS: 900, Lyric: ""},            // no lyrics -> ignored
		},
	})

	got := Spans(s)
	want := []Span{
		{Text: "Quan", StartMS: 297, EndMS: 594},
		{Text: "no duration", StartMS: 594, EndMS: 594 + songfile.DefaultEventDurationMS},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestSpansNilSong(t *testing.T) {
	if got := Spans(nil); got != nil {
		t.Fatalf("want nil, got %+v", got)
	}
}

// widthMeasure is a deterministic measure for the tests: each character "weighs" 1 unit.
func widthMeasure(s string) float64 {
	return float64(len([]rune(s)))
}

func TestWrapSpansIntoLinesRespectsMaxWidthWithoutSplittingSpans(t *testing.T) {
	spans := []Span{
		{Text: "Pa", StartMS: 0, EndMS: 300},
		{Text: "ra", StartMS: 300, EndMS: 600},
		{Text: "béns ", StartMS: 600, EndMS: 1200},
		{Text: "pra ", StartMS: 1200, EndMS: 1800},
		{Text: "vo", StartMS: 1800, EndMS: 2400},
		{Text: "cê", StartMS: 2400, EndMS: 3600},
	}

	// "Pa"+"ra"+"béns " = 9 characters, already more than 8 when adding "pra " -> it must break
	// before.
	lines := Wrap(spans, 8, widthMeasure)

	if len(lines) == 0 {
		t.Fatal("want at least one line")
	}

	var totalSpans int
	for _, line := range lines {
		totalSpans += len(line)
		w := widthMeasure(Text(line))
		if w > 8 && len(line) > 1 {
			t.Errorf("line %+v exceeds maxWidth (%v > 8) with more than one span", line, w)
		}
	}
	if totalSpans != len(spans) {
		t.Fatalf("want %d spans in total, got %d", len(spans), totalSpans)
	}
}

func TestWrapSpansIntoLinesNeverSplitsASingleOversizedSpan(t *testing.T) {
	spans := []Span{{Text: "supercalifragilisticexpialidocious", StartMS: 0, EndMS: 1000}}
	lines := Wrap(spans, 5, widthMeasure)

	if len(lines) != 1 || len(lines[0]) != 1 || lines[0][0].Text != spans[0].Text {
		t.Fatalf("a single span should not be broken, got %+v", lines)
	}
}

func TestWrapSpansIntoLinesEmpty(t *testing.T) {
	if lines := Wrap(nil, 100, widthMeasure); lines != nil {
		t.Fatalf("want nil for empty spans, got %+v", lines)
	}
}

func TestActiveSpanIndex(t *testing.T) {
	spans := []Span{
		{Text: "a", StartMS: 100, EndMS: 200},
		{Text: "b", StartMS: 200, EndMS: 300},
		{Text: "c", StartMS: 300, EndMS: 400},
	}

	cases := []struct {
		posMS int64
		want  int
	}{
		{posMS: 0, want: 0},   // before the start
		{posMS: 100, want: 0}, // exactly at the start of the first
		{posMS: 250, want: 1}, // in the middle
		{posMS: 999, want: 2}, // after the end
	}
	for _, c := range cases {
		if got := Active(spans, c.posMS); got != c.want {
			t.Errorf("Active(%d) = %d, want %d", c.posMS, got, c.want)
		}
	}
}

func TestActiveSpanIndexEmpty(t *testing.T) {
	if got := Active(nil, 500); got != 0 {
		t.Errorf("want 0 with empty spans, got %d", got)
	}
}

func TestLineIndexForSpan(t *testing.T) {
	lines := [][]Span{
		{{Text: "a"}, {Text: "b"}}, // global spans 0,1
		{{Text: "c"}},              // global span 2
		{{Text: "d"}, {Text: "e"}}, // global spans 3,4
	}

	cases := map[int]int{0: 0, 1: 0, 2: 1, 3: 2, 4: 2}
	for spanIdx, want := range cases {
		if got := LineOf(lines, spanIdx); got != want {
			t.Errorf("LineOf(%d) = %d, want %d", spanIdx, got, want)
		}
	}
}

func TestLineIndexForSpanEmptyLines(t *testing.T) {
	if got := LineOf(nil, 0); got != 0 {
		t.Errorf("want 0 with empty lines, got %d", got)
	}
}

func TestWrapRespectsSongBreaks(t *testing.T) {
	spans := []Span{{Text: "um "}, {Text: "dois "}, {Text: "três ", Break: model.LineBreak}, {Text: "quatro ", Break: model.PageBreak}, {Text: "cinco "}}
	var got []string
	for _, line := range Wrap(spans, 1000, widthMeasure) {
		got = append(got, Text(line))
	}
	if want := []string{"um dois ", "três ", "quatro cinco "}; !reflect.DeepEqual(got, want) {
		t.Errorf("lines %q, want %q", got, want)
	}
}
