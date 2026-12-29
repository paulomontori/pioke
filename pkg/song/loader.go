package song

import (
	"path/filepath"
	"strings"

	"pioke/pkg/i18n"
	"pioke/pkg/model"
	"pioke/pkg/parser"
)

// readers associates each recognized extension with the reader that translates it to the internal
// format.
var readers = map[string]func(path string) (*model.Karaoke, error){
	".json":     parseSongFile,
	".yaml":     parseSongFile,
	".yml":      parseSongFile,
	".musicxml": parser.ParseMusicXML,
	".xml":      parser.ParseMusicXML,
	".mxl":      parser.ParseMXL,
	".kar":      parser.ParseKar,
	".mid":      parser.ParseKar,
	".midi":     parser.ParseKar,
}

// headerReaders are the formats in which the list data can be read without translating the whole
// song. MIDI karaoke collections have thousands of files.
var headerReaders = map[string]func(path string) (*model.Karaoke, error){
	".kar":  parser.ParseKarHeader,
	".mid":  parser.ParseKarHeader,
	".midi": parser.ParseKarHeader,
}

func parseSongFile(path string) (*model.Karaoke, error) {
	s, err := parser.ParseSong(path)
	if err != nil {
		return nil, err
	}
	return parser.FromSong(s), nil
}

func readerFor(path string) (read func(string) (*model.Karaoke, error), ok bool) {
	read, ok = readers[strings.ToLower(filepath.Ext(path))]
	return read, ok
}

// LoadSong reads a song in any recognized format.
func LoadSong(filePath string) (*model.Karaoke, error) {
	read, ok := readerFor(filePath)
	if !ok {
		return nil, i18n.Errorf("unsupported file format: %s", filepath.Ext(filePath))
	}
	return read(filePath)
}

// LoadMetadata reads the song data that appears in the list.
func LoadMetadata(filePath string) (*SongMetadata, error) {
	read, ok := headerReaders[strings.ToLower(filepath.Ext(filePath))]
	if !ok {
		read = LoadSong
	}
	s, err := read(filePath)
	if err != nil {
		return nil, err
	}
	if s.Title == "" {
		return nil, i18n.Errorf("song without a title: %s", filePath)
	}
	_, hasLyrics := s.FirstLyricMS()
	return &SongMetadata{FilePath: filePath, Title: s.Title, Artist: s.Artist, BPM: s.BPM(), Key: s.Key, HasLyrics: hasLyrics}, nil
}
