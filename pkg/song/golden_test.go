package song

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"pioke/pkg/golden"
)

// TestGoldenHeader guarda os dados da lista de músicas, a duração e as cifras que aparecem na tela.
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
			fmt.Fprintf(&b, "lista: %q, %q, %d BPM, tom %q, com letra: %t\n", meta.Title, meta.Artist, meta.BPM, meta.Key, meta.HasLyrics)
			fmt.Fprintf(&b, "música: %q, %q, %d BPM, tom %q, compasso %q\n", s.Title, s.Artist, s.BPM(), s.Key, s.TimeSig)
			fmt.Fprintf(&b, "duração: %d ms\nletra: %t, em %d ms\n# cifras\n", s.DurationMS, hasLyrics, first)
			last := ""
			for _, c := range s.Chords {
				if c.Name != last { // a tela mantém a última cifra
					last = c.Name
					fmt.Fprintf(&b, "%7d %s\n", c.StartMS, last)
				}
			}
			golden.Check(t, path, b.String())
		})
	}
}
