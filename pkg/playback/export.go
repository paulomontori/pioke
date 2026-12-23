package playback

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"pioke/pkg/audio"
	"pioke/pkg/songfile"
	"pioke/pkg/synth"
)

// Export sintetiza a música e a salva em path, sem tocar (ver audio.Export). Como Render, pode levar
// alguns segundos.
func Export(s *songfile.Song, path string, opts Options) error {
	pcm := Render(s, opts)
	if len(pcm) == 0 {
		return errors.New("a música não tem nenhuma nota para exportar")
	}
	return audio.Export(path, pcm, synth.SampleRate, s.Title, s.Artist)
}

// maxNameLength limita o nome do arquivo exportado, em caracteres.
const maxNameLength = 80

// NewExportPath escolhe em dir um nome de arquivo para a música, a partir do título, sem repetir o de
// um arquivo que já existe.
func NewExportPath(dir, title string) string {
	name := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return ' ' // proibidos em algum sistema
		}
		return r
	}, title)
	name = strings.Join(strings.Fields(name), " ")
	if r := []rune(name); len(r) > maxNameLength {
		name = string(r[:maxNameLength])
	}
	name = strings.Trim(name, " .")
	if name == "" {
		name = "musica"
	}

	path := filepath.Join(dir, name+".mp3")
	for i := 2; ; i++ {
		if _, err := os.Lstat(path); err != nil {
			return path
		}
		path = filepath.Join(dir, fmt.Sprintf("%s (%d).mp3", name, i))
	}
}
