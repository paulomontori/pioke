package playback

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pioke/pkg/parser"
	"pioke/pkg/songfile"
	"pioke/pkg/synth"
)

func TestExport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.mp3")
	s := parser.FromSong(&songfile.Song{Title: "X", Timeline: []songfile.TimelineEvent{{DurationMS: 500, ChordStr: "C"}}})
	if err := Export(s, path, Options{Timbre: synth.TimbreAdditive}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Size() < 10_000 {
		t.Errorf("arquivo exportado: %v, %v", info, err)
	}
	if err := Export(parser.FromSong(&songfile.Song{}), path, Options{Timbre: synth.TimbreAdditive}); err == nil {
		t.Error("uma música vazia deveria dar erro")
	}
}

func TestNewExportPath(t *testing.T) {
	dir := t.TempDir()
	for title, want := range map[string]string{
		"Evidências":             "Evidências.mp3",
		"../../etc/passwd":       "etc passwd.mp3",
		`Quem? "Eu": A/B\C`:      "Quem Eu A B C.mp3",
		"Linha 1\nLinha 2":       "Linha 1 Linha 2.mp3",
		"...":                    "musica.mp3",
		"":                       "musica.mp3",
		strings.Repeat("é", 200): strings.Repeat("é", 80) + ".mp3",
	} {
		if got := NewExportPath(dir, title); got != filepath.Join(dir, want) {
			t.Errorf("NewExportPath(%q) = %q, esperado %q", title, got, want)
		}
	}

	for _, want := range []string{"A.mp3", "A (2).mp3", "A (3).mp3"} {
		got := NewExportPath(dir, "A")
		if got != filepath.Join(dir, want) {
			t.Fatalf("obtido %q, esperado %q", got, want)
		}
		if err := os.WriteFile(got, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
