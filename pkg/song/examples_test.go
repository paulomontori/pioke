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
		lyrics, accompaniment := 0, 0
		for _, ev := range s.Timeline {
			accompaniment += len(ev.Accompaniment)
			for _, syl := range ev.Syllables {
				if syl.Text != "" {
					lyrics++
				}
			}
		}
		notes := len(scoring.ExtractReferenceNotes(s))
		if s.Artist == "" || lyrics < 20 || notes < lyrics || accompaniment == 0 {
			t.Errorf("%s: artista %q, %d sílabas, %d notas, %d de acompanhamento", item.FilePath, s.Artist, lyrics, notes, accompaniment)
		}
	}
	if checked < 17 {
		t.Errorf("só %d partituras de exemplo encontradas", checked)
	}
}
