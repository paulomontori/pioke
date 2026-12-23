package synth_test

import (
	"path/filepath"
	"testing"

	"pioke/pkg/golden"
	"pioke/pkg/song"
	"pioke/pkg/synth"
)

func TestGoldenSound(t *testing.T) {
	for _, path := range golden.Songs(t) {
		t.Run(filepath.Base(path), func(t *testing.T) {
			s, err := song.LoadSong(path)
			if err != nil {
				t.Fatal(err)
			}
			golden.Check(t, path, synth.DescribeSound(s))
		})
	}
}
