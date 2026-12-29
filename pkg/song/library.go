package song

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"pioke/pkg/i18n"
	"pioke/pkg/model"
)

// SongMetadata holds a song's headers and main information
type SongMetadata struct {
	FilePath string
	Title    string
	Artist   string
	BPM      int
	Key      string

	HasLyrics bool // it has lyrics to sing, not just a melody or chords
}

// Library manages the song folder and its listing
type Library struct {
	songsDir string
	items    []SongMetadata
}

// NewLibrary creates the library for the given folder
func NewLibrary(dir string) *Library {
	return &Library{
		songsDir: dir,
		items:    make([]SongMetadata, 0),
	}
}

// Scan goes through the folder and maps the song files, in any recognized format
func (l *Library) Scan() ([]SongMetadata, error) {
	l.items = make([]SongMetadata, 0)

	entries, err := os.ReadDir(l.songsDir)
	if err != nil {
		return nil, i18n.Errorf("error reading the song folder: %w", err)
	}

	var paths []string
	for _, entry := range entries {
		if _, ok := readerFor(entry.Name()); ok && !entry.IsDir() {
			paths = append(paths, filepath.Join(l.songsDir, entry.Name()))
		}
	}

	found := make([]*SongMetadata, len(paths)) // nil = corrupted file or invalid format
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

	// Sorts the songs alphabetically by title; those with the same name stay in file order
	sort.SliceStable(l.items, func(i, j int) bool {
		return strings.ToLower(l.items[i].Title) < strings.ToLower(l.items[j].Title)
	})

	return l.items, nil
}

// GetSong loads the full song to be played by the engine
func (l *Library) GetSong(filePath string) (*model.Karaoke, error) {
	return LoadSong(filePath)
}

// Items returns the songs found in the last scan
func (l *Library) Items() []SongMetadata {
	return l.items
}

// Normalize removes accents and capitals, for the search.
func Normalize(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
