package playback

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"pioke/pkg/golden"
	"pioke/pkg/scoring"
	"pioke/pkg/song"
)

// TestGoldenReference guarda a melodia que vale nota, no original, em outro tom e velocidade, e
// interrompida no meio.
func TestGoldenReference(t *testing.T) {
	for _, path := range golden.Songs(t) {
		t.Run(filepath.Base(path), func(t *testing.T) {
			s, err := song.LoadSong(path)
			if err != nil {
				t.Fatal(err)
			}
			arranged := Options{Transpose: 3, Speed: 80}.Arrange(s)

			var b strings.Builder
			describe := func(title string, notes []scoring.ReferenceNote) {
				fmt.Fprintf(&b, "# %s\n", title)
				for _, n := range notes {
					fmt.Fprintf(&b, "%7d %7d %.2f %s\n", n.StartMS, n.EndMS(), n.FreqHz, golden.Lyric(path, n.Lyric))
				}
			}
			describe("original", scoring.ExtractReferenceNotes(s))
			describe(fmt.Sprintf("tom +3, 80%%: %s, %d BPM, %d ms", arranged.Key, arranged.BPM, arranged.TotalDurationMS()),
				scoring.ExtractReferenceNotes(arranged))
			half := scoring.ExtractReferenceNotes(Until(s, s.TotalDurationMS()/2))
			fmt.Fprintf(&b, "# até a metade: %d notas\n", len(half))
			golden.Check(t, path, b.String())
		})
	}
}
