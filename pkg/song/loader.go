package song

import (
	"fmt"
	"path/filepath"
	"strings"

	"pioke/pkg/model"
	"pioke/pkg/parser"
)

// readers associa cada extensão reconhecida ao leitor que a traduz para o formato interno.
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

// headerReaders são os formatos em que dá para ler os dados da lista sem traduzir a música toda. Coleções de
// karaokê em MIDI têm milhares de arquivos.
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
	read, ok := headerReaders[strings.ToLower(filepath.Ext(filePath))]
	if !ok {
		read = LoadSong
	}
	s, err := read(filePath)
	if err != nil {
		return nil, err
	}
	if s.Title == "" {
		return nil, fmt.Errorf("música sem título: %s", filePath)
	}
	_, hasLyrics := s.FirstLyricMS()
	return &SongMetadata{FilePath: filePath, Title: s.Title, Artist: s.Artist, BPM: s.BPM(), Key: s.Key, HasLyrics: hasLyrics}, nil
}
