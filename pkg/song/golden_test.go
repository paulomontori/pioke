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
			fmt.Fprintf(&b, "música: %q, %q, %d BPM, tom %q, compasso %q\n", s.Title, s.Artist, s.BPM, s.Key, s.TimeSig)
			fmt.Fprintf(&b, "duração: %d ms\nletra: %t, em %d ms\n# cifras\n", s.TotalDurationMS(), hasLyrics, first)
			last := ""
			for _, ev := range s.Timeline {
				if ev.ChordStr != "" && ev.ChordStr != last { // a tela mantém a última cifra
					last = ev.ChordStr
					fmt.Fprintf(&b, "%7d %s\n", ev.TimeMS, last)
				}
			}
			golden.Check(t, path, b.String())
		})
	}
}
