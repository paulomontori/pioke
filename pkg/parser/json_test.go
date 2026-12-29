package parser

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseSongEvidencias(t *testing.T) {
	// Finds evidencias.json from the project root or the test directory
	path := filepath.Join("..", "..", "songs", "evidencias.json")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		// Tries the path relative to the current directory if run from the root
		path = filepath.Join("songs", "evidencias.json")
	}

	song, err := ParseSong(path)
	if err != nil {
		t.Fatalf("error loading evidencias.json: %v", err)
	}

	if song.Title != "Evidências" {
		t.Errorf("want title 'Evidências', got '%s'", song.Title)
	}

	if song.Artist != "Chitãozinho & Xororó" {
		t.Errorf("want artist 'Chitãozinho & Xororó', got '%s'", song.Artist)
	}

	if len(song.Timeline) < 4 {
		t.Errorf("want at least 4 events in the timeline, got %d", len(song.Timeline))
	}

	firstEvent := song.Timeline[0]
	if firstEvent.ChordStr != "E" {
		t.Errorf("want first event chord 'E', got '%s'", firstEvent.ChordStr)
	}

	if firstEvent.Lyric == "" {
		t.Error("the lyrics of the first event should not be empty")
	}
}

func TestParseSongInvalidPath(t *testing.T) {
	_, err := ParseSong("non_existent_file.json")
	if err == nil {
		t.Error("want an error when loading a missing file, got nil")
	}
}
