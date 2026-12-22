package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnterDirWithSongs(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app, other, own := filepath.Join(root, "app"), filepath.Join(root, "outra"), filepath.Join(root, "propria")
	for _, dir := range []string{filepath.Join(app, songsDir), other, filepath.Join(own, songsDir)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ from, appDir, want string }{
		{other, app, app},
		{own, app, own},       // a pasta atual já tem músicas
		{other, other, other}, // não há músicas em lugar nenhum
	} {
		t.Chdir(tc.from)
		if err := enterDirWithSongs(tc.appDir); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.Getwd(); got != tc.want {
			t.Errorf("de %s com o programa em %s: foi para %s", tc.from, tc.appDir, got)
		}
	}
}

func TestDefaultUIOfPackages(t *testing.T) {
	defer func(old string) { defaultUI = old }(defaultUI)
	defaultUI = uiGUI
	for args, want := range map[string]string{"": uiGUI, "-guide=false": uiGUI, "a.yaml": uiTUI, "-out x.mp3": uiTUI, "-ui tui": uiTUI} {
		cfg, err := parsePlayArgs(strings.Fields(args), io.Discard)
		if err != nil || cfg.ui != want {
			t.Errorf("%q abre %q (err %v), esperado %q", args, cfg.ui, err, want)
		}
	}
	if _, err := parsePlayArgs(strings.Fields("-ui gui a.yaml"), io.Discard); err == nil {
		t.Error("-ui gui explícito com uma música deveria dar erro")
	}
}

func TestDefaultSongExists(t *testing.T) {
	if _, err := os.Stat(filepath.Join("..", "..", defaultSong)); err != nil {
		t.Error(err)
	}
}

func TestFindLocalFont(t *testing.T) {
	empty, dir := t.TempDir(), t.TempDir()
	if got := findLocalFont([]string{empty, dir}); got != "" {
		t.Errorf("sem arquivo, veio %q", got)
	}
	want := filepath.Join(dir, localFontName)
	if err := os.WriteFile(want, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := findLocalFont([]string{empty, dir}); got != want {
		t.Errorf("veio %q, esperava %q", got, want)
	}
}
