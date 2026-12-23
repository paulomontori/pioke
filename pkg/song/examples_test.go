package song

import (
	"path/filepath"
	"testing"

	"pioke/pkg/scoring"
)

// As partituras de exemplo precisam servir para o que o PioKe faz: letra para ler, melodia para dar
// nota e acompanhamento para tocar sem o guia.
func TestExampleScoresAreSingable(t *testing.T) {
	dir := filepath.Join("..", "..", "songs")
	items, err := NewLibrary(dir).Scan()
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, item := range items {
		switch filepath.Ext(item.FilePath) {
		case ".musicxml", ".mxl":
		default:
			continue
		}
		checked++
		s, err := LoadSong(item.FilePath)
		if err != nil {
			t.Errorf("%s: %v", item.FilePath, err)
			continue
		}
		if err := s.Validate(); err != nil {
			t.Errorf("%s: %v", item.FilePath, err)
		}
		lyrics, accompaniment := len(s.Lyrics), 0
		for _, tr := range s.Tracks {
			accompaniment += len(tr.Notes)
		}
		notes := len(scoring.ExtractReferenceNotes(s))
		if s.Artist == "" || lyrics < 20 || notes < lyrics || accompaniment == 0 {
			t.Errorf("%s: artista %q, %d sílabas, %d notas, %d de acompanhamento", item.FilePath, s.Artist, lyrics, notes, accompaniment)
		}
	}
	if checked < 19 {
		t.Errorf("só %d partituras de exemplo encontradas", checked)
	}
}

func TestExamplesWithPercussion(t *testing.T) {
	for _, file := range []string{"peixe-vivo-baiao.musicxml", "when-the-saints-com-bateria.musicxml"} {
		s, err := LoadSong(filepath.Join("..", "..", "songs", file))
		if err != nil {
			t.Fatal(err)
		}
		// Em nenhum trecho de 4 segundos a percussão para.
		at := int64(0)
		for _, tr := range s.Tracks {
			if !tr.Drums {
				continue
			}
			for _, n := range tr.Notes {
				if n.StartMS-at > 4000 {
					t.Errorf("%s: sem percussão entre %d e %d ms", file, at, n.StartMS)
				}
				at = n.StartMS
			}
		}
		if s.DurationMS-at > 4000 {
			t.Errorf("%s: sem percussão de %d ms até o fim (%d ms)", file, at, s.DurationMS)
		}
	}
}
