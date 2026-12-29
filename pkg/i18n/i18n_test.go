package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestEveryTextIsTranslated goes through the whole code looking for the texts given to this package, and
// checks them against the Portuguese catalog, both ways.
func TestEveryTextIsTranslated(t *testing.T) {
	used := map[string]bool{}
	files := token.NewFileSet()
	err := filepath.WalkDir(filepath.Join("..", ".."), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			return err
		}
		inside := file.Name.Name == "i18n"
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 || !isTranslation(call.Fun, inside) {
				return true
			}
			text, ok := literal(call.Args[0])
			if !ok {
				return true // a variable, whose text went through N
			}
			used[text] = true
			if _, ok := ptTexts[text]; !ok {
				t.Errorf("%s: no Portuguese text for %q", files.Position(call.Pos()), text)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for text := range ptTexts {
		if !used[text] {
			t.Errorf("pt.go: %q is not used", text)
		}
	}
}

func isTranslation(f ast.Expr, inside bool) bool {
	names := []string{"T", "N", "Sprintf", "Errorf", "Error"}
	if inside {
		id, ok := f.(*ast.Ident)
		return ok && slices.Contains(names, id.Name)
	}
	s, ok := f.(*ast.SelectorExpr)
	if !ok || !slices.Contains(names, s.Sel.Name) {
		return false
	}
	pkg, ok := s.X.(*ast.Ident)
	return ok && pkg.Name == "i18n"
}

// literal returns the value of a text written in the code, even if split with +.
func literal(e ast.Expr) (string, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		s, err := strconv.Unquote(e.Value)
		return s, err == nil
	case *ast.BinaryExpr:
		a, okA := literal(e.X)
		b, okB := literal(e.Y)
		return a + b, okA && okB
	}
	return "", false
}

func TestTranslationsKeepTheFormat(t *testing.T) {
	verbs := regexp.MustCompile(`%[-+0-9.]*[a-zA-Z%]`)
	for text, translated := range ptTexts {
		if a, b := verbs.FindAllString(text, -1), verbs.FindAllString(translated, -1); !slices.Equal(a, b) {
			t.Errorf("%q takes %v, but its translation takes %v", text, a, b)
		}
		if strings.HasSuffix(text, "\n") != strings.HasSuffix(translated, "\n") {
			t.Errorf("%q and its translation end differently", text)
		}
	}
}

func TestLanguage(t *testing.T) {
	defer Set(Current())
	if Current() != English {
		t.Errorf("starts in %q, want English", Current())
	}
	err := Error("no title")
	for _, c := range []struct {
		lang               Lang
		text, format, late string
	}{
		{English, "Songs", "3 songs", "no title"},
		{Portuguese, "Músicas", "3 músicas", "sem título"},
		{"", "Songs", "3 songs", "no title"},
	} {
		Set(c.lang)
		if got := []string{T("Songs"), Sprintf("%d songs", 3), err.Error()}; !slices.Equal(got, []string{c.text, c.format, c.late}) {
			t.Errorf("%q: %q", c.lang, got)
		}
	}
	Set(Portuguese)
	if got := T("not in the catalog"); got != "not in the catalog" {
		t.Errorf("a text without a translation became %q", got)
	}
}

func TestParse(t *testing.T) {
	for in, want := range map[string]Lang{"en": English, "pt": Portuguese, "PT": Portuguese, "pt-BR": Portuguese, "en_US": English} {
		if got, err := Parse(in); got != want || err != nil {
			t.Errorf("Parse(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "fr", "portuguese"} {
		if got, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) accepted as %q", in, got)
		}
	}
}
