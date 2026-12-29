package lyrics

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"pioke/pkg/golden"
	"pioke/pkg/song"
)

// TestGoldenLyrics keeps the lyrics that appear on screen, with their times.
func TestGoldenLyrics(t *testing.T) {
	for _, path := range golden.Songs(t) {
		t.Run(filepath.Base(path), func(t *testing.T) {
			s, err := song.LoadSong(path)
			if err != nil {
				t.Fatal(err)
			}
			var b strings.Builder
			for _, sp := range Spans(s) {
				fmt.Fprintf(&b, "%7d %7d %s\n", sp.StartMS, sp.EndMS, golden.Lyric(path, sp.Text))
			}
			golden.Check(t, path, b.String())
		})
	}
}
