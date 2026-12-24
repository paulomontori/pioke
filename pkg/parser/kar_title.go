package parser

import (
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var (
	// creditRe reconhece textos @T que não são o título nem o artista: autoria, contato e quem fez o arquivo.
	// "Words" ou "Lyric" sozinhos podem ser o título, como em "Boyzone - Words".
	creditRe = regexp.MustCompile(`(?i)\b(lyrics?|words)\s*(and\b|&|by\b|:)|\b(written|composed|composer|productions?|sequenced?|sequence|seq|copyright|midi|karaoke|kar|prod)\b(\s*(and|&|by|-|:|\.|\)|$))|\bwords\s+music\b|\b(music|version)\s*(by\b|:)|\b(letra|música|autor(es)?)\s*:|\(c\)|©|@|www\.|https?:|\be-?mail\s*:|sincronizad`)
	// makerRe reconhece, dentro do título, quem fez o arquivo, um número de versão ou parênteses vazios.
	makerRe = regexp.MustCompile(`(?i)\s*\((kar|seq|midi|karaoke)\b[^)]*\)|\s*\(\s*(\d{1,2}(\s*(,|e|&)\s*\d{1,2})*)?\s*\)\s*$`)
	byRe    = regexp.MustCompile(`(?i)^(.+?)\s+by\s+(.+)$`)
)

// cleanTitle tira os enfeites em volta de um texto, como em ">>> TÍTULO <<<".
func cleanTitle(s string) string {
	s = makerRe.ReplaceAllString(collapseWhitespace(s), "")
	return collapseWhitespace(strings.Trim(s, " \t\r\n<>*=~_-|#\"+"))
}

// chooseTitle decide título e artista a partir das marcas @T e do nome do arquivo. As marcas são livres e
// muitas trazem os dois juntos, em qualquer ordem, ou só o título; "Artista - Título.kar" é a convenção mais
// constante das coleções. O nome do arquivo vale quando as marcas o confirmam ou estão incompletas.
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
			return spelling(artist, fileTitle), spelling(title, fileArtist) // as marcas é que estão invertidas
		case artist == "" || containsName(tags, fileTitle) || containsName(tags, fileArtist):
			// A grafia das marcas costuma ter os acentos que o nome do arquivo perdeu.
			return spelling(title, fileTitle), spelling(artist, fileArtist)
		}
	}
	if title == "" {
		return firstNonEmpty(cleanTitle(name), "Sem título"), artist
	}
	if artist == "" {
		title, artist = splitTitle(title, name)
	} else if by, ok := strings.CutPrefix(strings.ToLower(artist), "by "); ok {
		artist = artist[len(artist)-len(by):]
	}
	return title, artist
}

// splitTitle separa um título que traz o artista junto: "Título - Artista", a ordem mais comum, ou "Título by
// Artista". Se os dois aparecem no nome do arquivo, vale a ordem de lá, com o artista antes.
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

// spelling prefere a grafia da marca quando é o mesmo nome e ela não está toda em maiúsculas.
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

// titleKey reduz um nome a letras e números, sem acentos, para comparar grafias diferentes.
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
