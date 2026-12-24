package song

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"pioke/pkg/model"
)

// SongMetadata armazena os cabeçalhos e informações principais de uma música
type SongMetadata struct {
	FilePath string
	Title    string
	Artist   string
	BPM      int
	Key      string

	HasLyrics bool // tem letra para cantar, e não só melodia ou cifras
}

// Library gerencia o diretório de músicas e sua listagem
type Library struct {
	songsDir string
	items    []SongMetadata
}

// NewLibrary instancia a biblioteca vinculada ao diretório especificado
func NewLibrary(dir string) *Library {
	return &Library{
		songsDir: dir,
		items:    make([]SongMetadata, 0),
	}
}

// Scan varre o diretório e mapeia os arquivos de música, em qualquer formato reconhecido
func (l *Library) Scan() ([]SongMetadata, error) {
	l.items = make([]SongMetadata, 0)

	entries, err := os.ReadDir(l.songsDir)
	if err != nil {
		return nil, fmt.Errorf("erro ao ler diretório de músicas: %w", err)
	}

	var paths []string
	for _, entry := range entries {
		if _, ok := readerFor(entry.Name()); ok && !entry.IsDir() {
			paths = append(paths, filepath.Join(l.songsDir, entry.Name()))
		}
	}

	found := make([]*SongMetadata, len(paths)) // nil = arquivo corrompido ou em formato inválido
	var next atomic.Int64
	var wg sync.WaitGroup
	for range runtime.NumCPU() {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < len(paths); i = int(next.Add(1)) - 1 {
				if meta, err := LoadMetadata(paths[i]); err == nil {
					found[i] = meta
				}
			}
		})
	}
	wg.Wait()
	for _, meta := range found {
		if meta != nil {
			l.items = append(l.items, *meta)
		}
	}

	// Ordena as músicas alfabeticamente por título; as de mesmo nome ficam na ordem dos arquivos
	sort.SliceStable(l.items, func(i, j int) bool {
		return strings.ToLower(l.items[i].Title) < strings.ToLower(l.items[j].Title)
	})

	return l.items, nil
}

// GetSong carrega a música completa para reprodução no engine
func (l *Library) GetSong(filePath string) (*model.Karaoke, error) {
	return LoadSong(filePath)
}

// Items retorna as músicas encontradas na última varredura
func (l *Library) Items() []SongMetadata {
	return l.items
}

// Normalize tira acentos e maiúsculas, para a busca.
func Normalize(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
