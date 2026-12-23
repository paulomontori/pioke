package synth_test

import (
	"path/filepath"
	"testing"

	"pioke/pkg/golden"
	"pioke/pkg/parser"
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

// TestKaraokeSoundMatches confere que as faixas e as cifras de model.Karaoke são as que tocam hoje.
func TestKaraokeSoundMatches(t *testing.T) {
	for _, path := range golden.Songs(t) {
		t.Run(filepath.Base(path), func(t *testing.T) {
			s, err := song.LoadSong(path)
			if err != nil {
				t.Fatal(err)
			}
			k := parser.FromSong(s)
			if err := k.Validate(); err != nil {
				t.Fatal(err)
			}
			for _, d := range []struct{ name, got, want string }{
				{"acompanhamento", synth.DescribeKaraokeTracks(k), synth.DescribeTracks(s)},
				{"cifras", synth.DescribeKaraokeChords(k, false), synth.DescribeChords(s)},
				{"cifras com a melodia guia", synth.DescribeKaraokeChords(k, true), synth.DescribeGuideChords(s)},
			} {
				if d.got != d.want {
					t.Errorf("%s diferente:\nagora:\n%.600s\nantes:\n%.600s", d.name, d.got, d.want)
				}
			}
		})
	}
}
