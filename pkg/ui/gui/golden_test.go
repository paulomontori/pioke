package gui

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pioke/pkg/golden"
	"pioke/pkg/model"
	"pioke/pkg/parser"
	"pioke/pkg/song"
)

// TestGoldenLyrics guarda a letra que aparece na tela, com seus tempos.
func TestGoldenLyrics(t *testing.T) {
	for _, path := range golden.Songs(t) {
		t.Run(filepath.Base(path), func(t *testing.T) {
			s, err := song.LoadSong(path)
			if err != nil {
				t.Fatal(err)
			}
			var b strings.Builder
			for _, sp := range buildLyricSpans(s) {
				fmt.Fprintf(&b, "%7d %7d %s\n", sp.StartMS, sp.EndMS, golden.Lyric(path, sp.Text))
			}
			golden.Check(t, path, b.String())
		})
	}
}

// TestGoldenLyricsKaraoke confere que model.Karaoke leva à mesma tela, antes de a tela passar a usá-lo.
func TestGoldenLyricsKaraoke(t *testing.T) {
	for _, path := range golden.Songs(t) {
		t.Run(filepath.Base(path), func(t *testing.T) {
			s, err := song.LoadSong(path)
			if err != nil {
				t.Fatal(err)
			}
			k := parser.FromSong(s)
			spans := slices.Clone(k.Lyrics)
			for _, sec := range k.Sections {
				spans = append(spans, model.Syllable{StartMS: sec.StartMS, DurationMS: sec.DurationMS, Text: sec.Name + " "})
			}
			slices.SortStableFunc(spans, func(a, b model.Syllable) int { return cmp.Compare(a.StartMS, b.StartMS) })
			var b strings.Builder
			for _, sp := range spans {
				fmt.Fprintf(&b, "%7d %7d %s\n", sp.StartMS, sp.StartMS+sp.DurationMS, golden.Lyric(path, sp.Text))
			}
			golden.Compare(t, path, b.String())
		})
	}
}
