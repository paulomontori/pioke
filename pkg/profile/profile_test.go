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
		t.Fatalf("without a file, it should start empty: %+v, %v", p, err)
	}
	p.Preferences = &Preferences{Timbre: "karplus", Level: "hard", Volume: 40}
	for _, tc := range []struct {
		song, level string
		score       int
		record      bool
	}{{"songs/a.mxl", "easy", 70, true}, {"songs/a.mxl", "easy", 70, false}, {"songs/a.mxl", "easy", 81, true}, {"songs/a.mxl", "hard", 20, true}} {
		if got := p.Submit(tc.song, tc.level, tc.score); got != tc.record {
			t.Errorf("%+v: record = %v", tc, got)
		}
	}
	for range 2 { // the second save replaces the existing file
		if err := p.Save(); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Load(path)
	if err != nil || *got.Preferences != *p.Preferences {
		t.Fatalf("read %+v, %v", got, err)
	}
	if best, ok := got.Best("other/folder/a.mxl", "easy"); !ok || best != 81 {
		t.Errorf("record read = %d, %v", best, ok)
	}
	if _, ok := got.Best("b.mxl", "easy"); ok {
		t.Error("a song never sung has no record")
	}
	if files, _ := os.ReadDir(filepath.Dir(path)); len(files) != 1 {
		t.Errorf("a temporary file was left behind: %v", files)
	}
}

func TestUnreadableFileIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := Load(path)
	if err == nil || p == nil {
		t.Fatalf("expected an error and a usable profile, got %v, %v", p, err)
	}
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path + ".unreadable"); string(data) != "{broken" {
		t.Errorf("the original file was lost: %q", data)
	}
}
