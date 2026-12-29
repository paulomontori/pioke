// Package i18n shows the app's texts in the language the person chose. The code is written in English, and
// each English text is also the key of its translation in the other languages' catalogs (see pt.go).
//
// i18n_test.go checks that every text given to this package as a literal has a translation.
package i18n

import (
	"fmt"
	"strings"
	"sync/atomic"
)

// Lang is a language of the app, as saved in the preferences and accepted by the -lang flag.
type Lang string

const (
	English    Lang = "en"
	Portuguese Lang = "pt"
)

// Langs are the available languages, in the order the menu goes through them.
var Langs = []Lang{English, Portuguese}

// Name returns the name of the language, in the language itself.
func (l Lang) Name() string {
	if l == Portuguese {
		return "Português"
	}
	return "English"
}

var portuguese atomic.Bool

// Set changes the language of every text from now on. Empty means English.
func Set(l Lang) { portuguese.Store(l == Portuguese) }

// Current returns the language in use.
func Current() Lang {
	if portuguese.Load() {
		return Portuguese
	}
	return English
}

// Parse reads a language code, with or without a region (e.g. "pt" or "pt-BR").
func Parse(s string) (Lang, error) {
	code, _, _ := strings.Cut(strings.ToLower(strings.ReplaceAll(s, "_", "-")), "-")
	for _, l := range Langs {
		if code == string(l) {
			return l, nil
		}
	}
	return "", Errorf("unknown language: %q (use en or pt)", s)
}

// T returns text in the current language, or text itself if there is no translation.
func T(text string) string {
	if portuguese.Load() {
		if translated, ok := ptTexts[text]; ok {
			return translated
		}
	}
	return text
}

// N marks a text that is translated later, by a call to T with a variable: package-level tables are filled
// before the language is known.
func N(text string) string { return text }

// Sprintf is fmt.Sprintf with the format in the current language.
func Sprintf(format string, args ...any) string { return fmt.Sprintf(T(format), args...) }

// Errorf is fmt.Errorf with the format in the current language.
func Errorf(format string, args ...any) error { return fmt.Errorf(T(format), args...) }

// Error creates an error whose message follows the language in use when it is shown, not when it is created.
// Like errors.New, each call returns a different error.
func Error(text string) error { return &textError{text} }

type textError struct{ text string }

func (e *textError) Error() string { return T(e.text) }
