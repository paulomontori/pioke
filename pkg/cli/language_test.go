package cli

import (
	"os"
	"testing"

	"pioke/pkg/i18n"
)

func TestLanguage(t *testing.T) {
	t.Chdir(t.TempDir())
	check := func(saved string, want i18n.Lang, args ...string) {
		t.Helper()
		if got := language(args); got != want {
			t.Errorf("pioke.json %s, args %q: %q, want %q", saved, args, got, want)
		}
	}
	check("missing", i18n.English)
	check("missing", i18n.Portuguese, "-lang", "pt")
	check("missing", i18n.Portuguese, "song.mxl", "--lang=pt-BR")
	check("missing", i18n.English, "-lang", "klingon")
	check("missing", i18n.English, "-lang")
	check("missing", i18n.English, "lang", "pt")

	// The choice made in the window also applies to the terminal, unless the flag says otherwise.
	if err := os.WriteFile("pioke.json", []byte(`{"preferences":{"language":"pt"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	check("pt", i18n.Portuguese)
	check("pt", i18n.English, "-lang=en")
	if err := os.WriteFile("pioke.json", []byte(`{"preferences":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	check("without a language", i18n.English)
	if err := os.WriteFile("pioke.json", []byte(`{broken`), 0o644); err != nil {
		t.Fatal(err)
	}
	check("broken", i18n.English)
	if _, err := os.Stat("pioke.json"); err != nil {
		t.Error("reading the language must not touch the file:", err)
	}
}
