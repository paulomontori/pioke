package song

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLibraryScan(t *testing.T) {
	tempDir := t.TempDir()

	// Valid file 1 (JSON with a metadata wrapper)
	song1 := []byte(`{
		"metadata": {
			"title": "Evidências",
			"artist": "Chitãozinho & Xororó",
			"bpm": 90,
			"key": "E"
		}
	}`)
	_ = os.WriteFile(filepath.Join(tempDir, "evidencias.json"), song1, 0644)

	// Valid file 2 (flat JSON)
	song2 := []byte(`{
		"title": "Ainda Ontem Chorei de Saudade",
		"artist": "João Mineiro & Marciano",
		"bpm": 110,
		"key": "A"
	}`)
	_ = os.WriteFile(filepath.Join(tempDir, "ainda_ontem.json"), song2, 0644)

	// Valid file 3 (flat YAML)
	song3 := []byte(`
title: "Boate Azul"
artist: "Joaquim & Manuel"
bpm: 105
key: "Dm"
`)
	_ = os.WriteFile(filepath.Join(tempDir, "boate_azul.yaml"), song3, 0644)

	// Invalid file (must be ignored because of the extension)
	_ = os.WriteFile(filepath.Join(tempDir, "invalid.txt"), []byte("any content"), 0644)

	// Invalid JSON file without a title (must be ignored)
	_ = os.WriteFile(filepath.Join(tempDir, "no_title.json"), []byte(`{"foo": "bar"}`), 0644)

	lib := NewLibrary(tempDir)
	items, err := lib.Scan()
	if err != nil {
		t.Fatalf("unexpected error in Scan: %v", err)
	}

	if len(items) != 3 {
		t.Fatalf("want 3 tracks in the library, found %d", len(items))
	}

	// Checks the alphabetical order by title ("Ainda Ontem...", "Boate Azul", "Evidências")
	if items[0].Title != "Ainda Ontem Chorei de Saudade" {
		t.Errorf("want first song 'Ainda Ontem Chorei de Saudade', got '%s'", items[0].Title)
	}

	if items[1].Title != "Boate Azul" {
		t.Errorf("want second song 'Boate Azul', got '%s'", items[1].Title)
	}

	if items[2].Title != "Evidências" {
		t.Errorf("want third song 'Evidências', got '%s'", items[2].Title)
	}
}

func TestLibraryGetSong(t *testing.T) {
	tempDir := t.TempDir()

	// JSON test
	jsonPath := filepath.Join(tempDir, "song.json")
	jsonContent := []byte(`{
		"title": "Test JSON Song",
		"artist": "Test Artist",
		"timeline": []
	}`)
	_ = os.WriteFile(jsonPath, jsonContent, 0644)

	// YAML test
	yamlPath := filepath.Join(tempDir, "song.yaml")
	yamlContent := []byte(`
title: "Test YAML Song"
artist: "Test Artist 2"
timeline: []
`)
	_ = os.WriteFile(yamlPath, yamlContent, 0644)

	lib := NewLibrary(tempDir)

	songJSON, err := lib.GetSong(jsonPath)
	if err != nil {
		t.Fatalf("error getting a JSON song with GetSong: %v", err)
	}
	if songJSON.Title != "Test JSON Song" {
		t.Errorf("want title 'Test JSON Song', got '%s'", songJSON.Title)
	}

	songYAML, err := lib.GetSong(yamlPath)
	if err != nil {
		t.Fatalf("error getting a YAML song with GetSong: %v", err)
	}
	if songYAML.Title != "Test YAML Song" {
		t.Errorf("want title 'Test YAML Song', got '%s'", songYAML.Title)
	}
}

// evidencias_2.json has no times: without the parser's validation, every event fell at 0ms.
func TestLoadSongFillsMissingTimesAndMetadata(t *testing.T) {
	s, err := LoadSong(filepath.Join("..", "..", "songs", "evidencias_2.json"))
	if err != nil {
		t.Fatal(err)
	}
	if s.Title != "Evidências" || s.BPM() != 99 || s.Key != "E" || s.TimeSig != "4/4" {
		t.Errorf("metadata not promoted: %q bpm=%d key=%q time signature=%q", s.Title, s.BPM(), s.Key, s.TimeSig)
	}
	for i := 1; i < len(s.Chords); i++ {
		if s.Chords[i].StartMS <= s.Chords[i-1].StartMS {
			t.Fatalf("chord %d at %dms does not come after the previous one", i, s.Chords[i].StartMS)
		}
	}
}

func TestLoadSongRejectsInvalidTimestamp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.yaml")
	_ = os.WriteFile(path, []byte("title: X\ntimeline:\n  - timestamp: abc\n"), 0o644)
	if _, err := LoadSong(path); err == nil {
		t.Error("want an error for an invalid timestamp")
	}
}

func TestMetadataKnowsIfThereAreLyrics(t *testing.T) {
	dir := t.TempDir()
	score := func(lyric string) string {
		return `<score-partwise><work><work-title>T</work-title></work><part-list><score-part id="P"><part-name>Voz</part-name></score-part></part-list>
			<part id="P"><measure><attributes><divisions>1</divisions></attributes><note><pitch><step>C</step><octave>4</octave></pitch><duration>4</duration>` + lyric + `</note></measure></part></score-partwise>`
	}
	for name, tc := range map[string]struct {
		content string
		want    bool
	}{
		"sung.musicxml":         {score(`<lyric><text>lá</text></lyric>`), true},
		"instrumental.musicxml": {score(""), false},
		"sung.yaml":             {"title: T\nartist: A\nbpm: 100\ntimeline:\n  - {timestamp: \"00:00.00\", lyric: \"[INTRO]\", chord: C}\n  - {timestamp: \"00:02.00\", lyric: \"lá\", chord: G}\n", true},
		"chords.yaml":           {"title: T\nartist: A\nbpm: 100\ntimeline:\n  - {timestamp: \"00:00.00\", lyric: \"[INTRO]\", chord: C}\n  - {timestamp: \"00:02.00\", chord: G}\n", false},
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadSong(path); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if meta, err := LoadMetadata(path); err != nil || meta.HasLyrics != tc.want {
			t.Errorf("%s: %+v, %v", name, meta, err)
		}
	}
}
