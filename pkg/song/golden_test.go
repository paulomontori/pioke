package song

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"pioke/pkg/golden"
)

// TestGoldenHeader keeps the data of the song list, the duration and the chords that appear on
// screen.
func TestGoldenHeader(t *testing.T) {
	for _, path := range golden.Songs(t) {
		t.Run(filepath.Base(path), func(t *testing.T) {
			meta, err := LoadMetadata(path)
			if err != nil {
				t.Fatal(err)
			}
			s, err := LoadSong(path)
			if err != nil {
				t.Fatal(err)
			}
			first, hasLyrics := s.FirstLyricMS()

			var b strings.Builder
			fmt.Fprintf(&b, "list: %q, %q, %d BPM, key %q, with lyrics: %t\n", meta.Title, meta.Artist, meta.BPM, meta.Key, meta.HasLyrics)
			fmt.Fprintf(&b, "song: %q, %q, %d BPM, key %q, time signature %q\n", s.Title, s.Artist, s.BPM(), s.Key, s.TimeSig)
			fmt.Fprintf(&b, "duration: %d ms\nlyrics: %t, at %d ms\n# chords\n", s.DurationMS, hasLyrics, first)
			last := ""
			for _, c := range s.Chords {
				if c.Name != last { // the screen keeps the last chord
					last = c.Name
					fmt.Fprintf(&b, "%7d %s\n", c.StartMS, last)
				}
			}
			golden.Check(t, path, b.String())
		})
	}
}
