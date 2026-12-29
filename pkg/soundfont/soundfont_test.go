package soundfont

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestEmbeddedFontHasEveryClosestInstrument(t *testing.T) {
	sf, complete, err := Font()
	if err != nil {
		t.Fatal(err)
	}
	if complete {
		t.Error("the built-in file is only a selection")
	}
	var programs []int
	drums := false
	for _, p := range sf.Presets {
		if p.BankNumber == 128 {
			drums = true
		} else {
			programs = append(programs, int(p.PatchNumber))
		}
	}
	if !drums {
		t.Error("the drum kit is missing")
	}
	for program := range 128 {
		if c := Closest(program); !slices.Contains(programs, c) {
			t.Errorf("program %d becomes %d, which is not in the file", program, c)
		}
	}
	for _, p := range programs {
		if Closest(p) != p {
			t.Errorf("program %d is in the file, but becomes %d", p, Closest(p))
		}
	}
}

func TestUse(t *testing.T) {
	t.Cleanup(func() { custom = nil })
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for name, path := range map[string]string{
		"missing":      filepath.Join(dir, "missing.sf2"),
		"empty":        write("empty.sf2", nil),
		"another type": write("text.sf2", []byte("this is not a SoundFont, just some text")),
		"cut short":    write("cut.sf2", embedded[:len(embedded)/2]),
	} {
		if err := Use(path); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if _, complete, err := Font(); complete || err != nil {
		t.Errorf("a bad file must not replace the built-in one: complete=%v err=%v", complete, err)
	}
	if err := Use(write("good.sf2", embedded)); err != nil {
		t.Fatal(err)
	}
	if _, complete, _ := Font(); !complete {
		t.Error("the user's file should be in use")
	}
}

func TestUseLazily(t *testing.T) {
	t.Cleanup(func() { custom, local = nil, "" })
	path := filepath.Join(t.TempDir(), "instrumentos.sf2")

	if err := os.WriteFile(path, []byte("not a SoundFont"), 0o600); err != nil {
		t.Fatal(err)
	}
	UseLazily(path)
	if sf, complete, err := Font(); sf == nil || complete || err != nil {
		t.Errorf("with a bad file the built-in one should be used: complete=%v err=%v", complete, err)
	}

	if err := os.WriteFile(path, embedded, 0o600); err != nil {
		t.Fatal(err)
	}
	UseLazily(path)
	if _, complete, err := Font(); !complete || err != nil {
		t.Errorf("the local file should be in use: complete=%v err=%v", complete, err)
	}
}
