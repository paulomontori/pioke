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
		t.Error("o arquivo embutido é só uma seleção")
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
		t.Error("falta a bateria")
	}
	for program := range 128 {
		if c := Closest(program); !slices.Contains(programs, c) {
			t.Errorf("programa %d vira %d, que não está no arquivo", program, c)
		}
	}
	for _, p := range programs {
		if Closest(p) != p {
			t.Errorf("programa %d está no arquivo, mas vira %d", p, Closest(p))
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
		"inexistente": filepath.Join(dir, "nada.sf2"),
		"vazio":       write("vazio.sf2", nil),
		"outro tipo":  write("texto.sf2", []byte("isto não é um SoundFont, é só um texto")),
		"cortado":     write("cortado.sf2", embedded[:len(embedded)/2]),
	} {
		if err := Use(path); err == nil {
			t.Errorf("%s: esperava erro", name)
		}
	}
	if _, complete, err := Font(); complete || err != nil {
		t.Errorf("um arquivo ruim não pode trocar o embutido: complete=%v err=%v", complete, err)
	}
	if err := Use(write("bom.sf2", embedded)); err != nil {
		t.Fatal(err)
	}
	if _, complete, _ := Font(); !complete {
		t.Error("o arquivo do usuário deveria estar em uso")
	}
}
