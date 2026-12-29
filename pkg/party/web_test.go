package party

import (
	"regexp"
	"strings"
	"testing"

	"pioke/pkg/i18n"
)

// TestPageTextsAreTranslated checks that everything the phones' page shows has its Portuguese text, and that
// no translation is left over.
func TestPageTextsAreTranslated(t *testing.T) {
	file := func(name string) string {
		data, err := webFiles.ReadFile("web/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(data), "\r\n", "\n")
	}
	const literal = `(?:'([^'\n]*)'|"([^"\n]*)")`
	placeholders := regexp.MustCompile(`\{\w+\}`)

	portuguese := map[string]bool{} // text -> used
	for _, m := range regexp.MustCompile(`(?m)^  `+literal+`: `+literal+`,$`).FindAllStringSubmatch(file("pt.js"), -1) {
		text, translated := m[1]+m[2], m[3]+m[4]
		portuguese[text] = false
		if a, b := placeholders.FindString(text), placeholders.FindString(translated); a != b {
			t.Errorf("%q has %q, but its translation has %q", text, a, b)
		}
	}
	use := func(text string) {
		if _, ok := portuguese[text]; !ok {
			t.Errorf("no translation for %q", text)
		}
		portuguese[text] = true
	}

	page := file("index.html")
	for _, m := range regexp.MustCompile(`(?:aria-label|placeholder)="([^"]*)"`).FindAllStringSubmatch(page, -1) {
		use(m[1])
	}
	_, body, _ := strings.Cut(page, "<body>")
	for _, m := range regexp.MustCompile(`>([^<]*)<`).FindAllStringSubmatch(body, -1) {
		if text := strings.TrimSpace(m[1]); regexp.MustCompile(`\pL`).MatchString(text) {
			use(text)
		}
	}
	for _, m := range regexp.MustCompile(`\bt\(`+literal).FindAllStringSubmatch(file("app.js"), -1) {
		use(m[1] + m[2])
	}
	for _, e := range Emojis {
		use(e.Name)
	}
	for text, used := range portuguese {
		if !used {
			t.Errorf("translation of %q is not used", text)
		}
	}
}

func TestPhonesFollowTheLanguage(t *testing.T) {
	defer i18n.Set(i18n.Current())
	for _, lang := range i18n.Langs {
		i18n.Set(lang)
		if got := New(nil).state(guest{}).Lang; got != lang {
			t.Errorf("the phones get %q, want %q", got, lang)
		}
	}
}
