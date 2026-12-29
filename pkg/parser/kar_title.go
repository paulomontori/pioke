package parser

import (
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"pioke/pkg/i18n"
)

var (
	// creditRe recognizes @T texts that are neither the title nor the artist: authorship, contact
	// and who made the file. "Words" or "Lyric" by themselves can be the title, as in "Boyzone -
	// Words".
	creditRe = regexp.MustCompile(`(?i)\b(lyrics?|words)\s*(and\b|&|by\b|:)|\b(written|composed|composer|productions?|sequenced?|sequence|seq|copyright|midi|karaoke|kar|prod)\b(\s*(and|&|by|-|:|\.|\)|$))|\bwords\s+music\b|\b(music|version)\s*(by\b|:)|\b(letra|música|autor(es)?)\s*:|\(c\)|©|@|www\.|https?:|\be-?mail\s*:|sincronizad`)
	// makerRe recognizes, inside the title, who made the file, a version number or empty
	// parentheses.
	makerRe = regexp.MustCompile(`(?i)\s*\((kar|seq|midi|karaoke)\b[^)]*\)|\s*\(\s*(\d{1,2}(\s*(,|e|&)\s*\d{1,2})*)?\s*\)\s*$`)
	byRe    = regexp.MustCompile(`(?i)^(.+?)\s+by\s+(.+)$`)
)

// cleanTitle removes the decoration around a text, as in ">>> TITLE <<<".
func cleanTitle(s string) string {
	s = makerRe.ReplaceAllString(collapseWhitespace(s), "")
	return collapseWhitespace(strings.Trim(s, " \t\r\n<>*=~_-|#\"+"))
}

// chooseTitle decides the title and the artist from the @T marks and the file name. The marks are
// free-form and many bring the two together, in any order, or only the title; "Artist - Title.kar"
// is the most constant convention of the collections. The file name is used when the marks confirm
// it or are incomplete.
func chooseTitle(title, artist, path string) (string, string) {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if !strings.Contains(name, " ") {
		name = strings.ReplaceAll(name, "_", " ")
	}
	name = collapseWhitespace(name)

	if parts := strings.Split(name, " - "); len(parts) == 2 && !creditRe.MatchString(name) {
		fileArtist, fileTitle := cleanTitle(parts[0]), cleanTitle(parts[1])
		tags := titleKey(title + artist)
		switch {
		case fileArtist == "" || fileTitle == "":
		case artist != "" && sameName(title, fileArtist) && sameName(artist, fileTitle):
			return spelling(artist, fileTitle), spelling(title, fileArtist) // it is the marks that are the other way around
		case artist == "" || containsName(tags, fileTitle) || containsName(tags, fileArtist):
			// The spelling in the marks usually has the accents that the file name lost.
			return spelling(title, fileTitle), spelling(artist, fileArtist)
		}
	}
	if title == "" {
		return firstNonEmpty(cleanTitle(name), i18n.T("Untitled")), artist
	}
	if artist == "" {
		title, artist = splitTitle(title, name)
	} else if by, ok := strings.CutPrefix(strings.ToLower(artist), "by "); ok {
		artist = artist[len(artist)-len(by):]
	}
	return title, artist
}

// splitTitle separates a title that brings the artist along: "Title - Artist", the most common
// order, or "Title by Artist". If both appear in the file name, its order is used, with the artist
// first.
func splitTitle(s, fileName string) (title, artist string) {
	if m := byRe.FindStringSubmatch(s); m != nil {
		return cleanTitle(m[1]), cleanTitle(m[2])
	}
	a, b, ok := strings.Cut(s, " - ")
	if a, b = cleanTitle(a), cleanTitle(b); !ok || a == "" || b == "" {
		return s, ""
	}
	file := titleKey(fileName)
	if i := strings.Index(file, prefix(titleKey(a), 10)); i >= 0 && titleKey(a) != "" {
		if j := strings.Index(file, prefix(titleKey(b), 10)); j > i {
			return b, a
		}
	}
	return a, b
}

// spelling prefers the spelling of the mark when it is the same name and is not all in capitals.
func spelling(tag, file string) string {
	if sameName(tag, file) && strings.ToUpper(tag) != tag {
		return tag
	}
	return file
}

func sameName(a, b string) bool { return titleKey(a) != "" && titleKey(a) == titleKey(b) }

func containsName(key, name string) bool {
	k := titleKey(name)
	return len(k) >= 3 && strings.Contains(key, k)
}

// titleKey reduces a name to letters and digits, without accents, to compare different spellings.
func titleKey(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, norm.NFD.String(s))
}

func prefix(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
