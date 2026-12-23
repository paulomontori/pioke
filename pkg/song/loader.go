package song

import (
	"fmt"
	"path/filepath"
	"strings"

	"pioke/pkg/model"
	"pioke/pkg/parser"
	"pioke/pkg/songfile"
)

// readers associa cada extensão reconhecida ao leitor que a traduz para o formato interno.
var readers = map[string]func(path string) (*model.Karaoke, error){
	".json":     fromSong(parser.ParseSong),
	".yaml":     fromSong(parser.ParseSong),
	".yml":      fromSong(parser.ParseSong),
	".musicxml": fromSong(parser.ParseMusicXML),
	".xml":      fromSong(parser.ParseMusicXML),
	".mxl":      fromSong(parser.ParseMXL),
}

func fromSong(parse func(string) (*songfile.Song, error)) func(string) (*model.Karaoke, error) {
	return func(path string) (*model.Karaoke, error) {
		s, err := parse(path)
		if err != nil {
			return nil, err
		}
		return parser.FromSong(s), nil
	}
}

func readerFor(path string) (read func(string) (*model.Karaoke, error), ok bool) {
	read, ok = readers[strings.ToLower(filepath.Ext(path))]
	return read, ok
}

// LoadSong lê uma música em qualquer formato reconhecido.
func LoadSong(filePath string) (*model.Karaoke, error) {
	read, ok := readerFor(filePath)
	if !ok {
		return nil, fmt.Errorf("formato de arquivo não suportado: %s", filepath.Ext(filePath))
	}
	return read(filePath)
}

// LoadMetadata lê os dados de uma música que aparecem na lista.
func LoadMetadata(filePath string) (*SongMetadata, error) {
	s, err := LoadSong(filePath)
	if err != nil {
		return nil, err
	}
	if s.Title == "" {
		return nil, fmt.Errorf("música sem título: %s", filePath)
	}
	_, hasLyrics := s.FirstLyricMS()
	return &SongMetadata{FilePath: filePath, Title: s.Title, Artist: s.Artist, BPM: s.BPM(), Key: s.Key, HasLyrics: hasLyrics}, nil
}
