package profile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	p, err := Load(path)
	if err != nil || p.Preferences != nil {
		t.Fatalf("sem arquivo, deveria começar vazio: %+v, %v", p, err)
	}
	p.Preferences = &Preferences{Timbre: "karplus", Level: "hard", Volume: 40}
	for _, tc := range []struct {
		song, level string
		score       int
		record      bool
	}{{"songs/a.mxl", "easy", 70, true}, {"songs/a.mxl", "easy", 70, false}, {"songs/a.mxl", "easy", 81, true}, {"songs/a.mxl", "hard", 20, true}} {
		if got := p.Submit(tc.song, tc.level, tc.score); got != tc.record {
			t.Errorf("%+v: recorde = %v", tc, got)
		}
	}
	for range 2 { // a segunda gravação troca o arquivo existente
		if err := p.Save(); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Load(path)
	if err != nil || *got.Preferences != *p.Preferences {
		t.Fatalf("lido %+v, %v", got, err)
	}
	if best, ok := got.Best("outra/pasta/a.mxl", "easy"); !ok || best != 81 {
		t.Errorf("recorde lido = %d, %v", best, ok)
	}
	if _, ok := got.Best("b.mxl", "easy"); ok {
		t.Error("música nunca cantada não tem recorde")
	}
	if files, _ := os.ReadDir(filepath.Dir(path)); len(files) != 1 {
		t.Errorf("sobrou arquivo temporário: %v", files)
	}
}

func TestUnreadableFileIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte("{quebrado"), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := Load(path)
	if err == nil || p == nil {
		t.Fatalf("esperava erro e um perfil utilizável, obtido %v, %v", p, err)
	}
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path + ".ilegivel"); string(data) != "{quebrado" {
		t.Errorf("o arquivo original se perdeu: %q", data)
	}
}
