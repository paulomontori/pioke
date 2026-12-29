package parser

import (
	"os"
	"testing"
	"time"

	"pioke/pkg/songfile"
)

func TestParseTimestamp(t *testing.T) {
	tests := []struct {
		input    string
		expected time.Duration
		wantErr  bool
	}{
		{"01:23.45", 83450 * time.Millisecond, false},
		{"12.34", 12340 * time.Millisecond, false},
		{"00:05", 5 * time.Second, false},
		{"invalid", 0, true},
		{"12:34:56", 0, true},
	}

	for _, tt := range tests {
		got, err := parseTimestamp(tt.input)
		if (err != nil) != tt.wantErr {
			t.Errorf("parseTimestamp(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			continue
		}
		if !tt.wantErr && got != tt.expected {
			t.Errorf("parseTimestamp(%q) = %v, want %v", tt.input, got, tt.expected)
		}
	}
}

func TestParseSongJSON(t *testing.T) {
	jsonContent := `{
		"metadata": {
			"title": "Test Song",
			"artist": "Test Artist",
			"bpm": 120
		},
		"timeline": [
			{
				"timestamp": "00:01.00",
				"lyric": "Hello"
			},
			{
				"time_ms": 2000,
				"lyric": "World"
			}
		]
	}`

	tmpFile, err := os.CreateTemp("", "song_test_*.json")
	if err != nil {
		t.Fatalf("error creating a temporary file: %v", err)
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.WriteString(jsonContent); err != nil {
		t.Fatalf("error writing to the temporary file: %v", err)
	}
	tmpFile.Close()

	song, err := ParseSong(tmpFile.Name())
	if err != nil {
		t.Fatalf("ParseSong failed: %v", err)
	}

	if song.Title != "Test Song" {
		t.Errorf("want title 'Test Song', got %q", song.Title)
	}
	if song.Artist != "Test Artist" {
		t.Errorf("want artist 'Test Artist', got %q", song.Artist)
	}
	if len(song.Timeline) != 2 {
		t.Fatalf("want 2 events in the timeline, got %d", len(song.Timeline))
	}

	// Event 0: Timestamp 1s. The next event is 2s. Inferred duration = 1000ms
	if song.Timeline[0].DurationMS != 1000 {
		t.Errorf("want event 0 duration 1000ms, got %d", song.Timeline[0].DurationMS)
	}
	if song.Timeline[0].Duration != 1000*time.Millisecond {
		t.Errorf("want event 0 Duration (start time) 1000ms, got %v", song.Timeline[0].Duration)
	}

	// Event 1: Last event, inherits the duration of the previous one (1000ms)
	if song.Timeline[1].DurationMS != 1000 {
		t.Errorf("want event 1 duration 1000ms, got %d", song.Timeline[1].DurationMS)
	}
	if song.Timeline[1].Duration != 2000*time.Millisecond {
		t.Errorf("want event 1 Duration (start time) 2000ms, got %v", song.Timeline[1].Duration)
	}
}

func TestValidateAndProcessSong_AutoCalculateTimes(t *testing.T) {
	// Scenario 1: Song without time_ms, duration_ms and timestamp. BPM = 99, TimeSig = 4/4.
	// Duration of 1 beat = 60000 / 99 = 606.06 ms. Duration of 1 measure (4 beats) = 2424 ms
	song := &songfile.Song{
		Metadata: songfile.Metadata{
			Title:   "Evidências",
			BPM:     99,
			TimeSig: "4/4",
		},
		Timeline: []songfile.TimelineEvent{
			{ChordStr: "E"},
			{ChordStr: "E5+"},
			{ChordStr: "A"},
		},
	}

	err := validateAndProcessSong(song)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expectedDurationMS := int64(2424)

	// Event 0
	if song.Timeline[0].TimeMS != 0 {
		t.Errorf("event 0: want TimeMS 0, got %d", song.Timeline[0].TimeMS)
	}
	if song.Timeline[0].DurationMS != expectedDurationMS {
		t.Errorf("event 0: want DurationMS %d, got %d", expectedDurationMS, song.Timeline[0].DurationMS)
	}
	if song.Timeline[0].Duration != 0 {
		t.Errorf("event 0: want Duration (start time) 0, got %v", song.Timeline[0].Duration)
	}
	if song.Timeline[0].Chord == nil || song.Timeline[0].Chord.Name != "E" {
		t.Errorf("event 0: the Chord object was not filled in correctly")
	}

	// Event 1
	if song.Timeline[1].TimeMS != expectedDurationMS {
		t.Errorf("event 1: want TimeMS %d, got %d", expectedDurationMS, song.Timeline[1].TimeMS)
	}
	if song.Timeline[1].Duration != time.Duration(expectedDurationMS)*time.Millisecond {
		t.Errorf("event 1: want Duration (start time) %v, got %v", time.Duration(expectedDurationMS)*time.Millisecond, song.Timeline[1].Duration)
	}

	// Event 2
	if song.Timeline[2].TimeMS != expectedDurationMS*2 {
		t.Errorf("event 2: want TimeMS %d, got %d", expectedDurationMS*2, song.Timeline[2].TimeMS)
	}
}

func TestValidateAndProcessSong_ExplicitTimes(t *testing.T) {
	// Scenario 2: Song with explicit times (like parabens.yaml)
	song := &songfile.Song{
		Metadata: songfile.Metadata{
			Title: "Parabéns",
		},
		Timeline: []songfile.TimelineEvent{
			{TimeMS: 0, DurationMS: 1636},
			{TimeMS: 1636, DurationMS: 1636},
			{TimeMS: 3272, DurationMS: 2500},
		},
	}

	err := validateAndProcessSong(song)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Checks that the times were kept and Duration was filled in with the start time
	if song.Timeline[1].TimeMS != 1636 {
		t.Errorf("event 1: TimeMS was changed, want 1636, got %d", song.Timeline[1].TimeMS)
	}
	if song.Timeline[2].DurationMS != 2500 {
		t.Errorf("event 2: want DurationMS 2500, got %d", song.Timeline[2].DurationMS)
	}
	if song.Timeline[2].Duration != 3272*time.Millisecond {
		t.Errorf("event 2: want Duration (start time) 3272ms, got %v", song.Timeline[2].Duration)
	}
}

func TestValidateAndProcessSong_InheritDuration(t *testing.T) {
	// Scenario 3: Song with an explicit first duration, and the following ones empty (like
	// evidencias_2.json)
	song := &songfile.Song{
		Metadata: songfile.Metadata{
			Title: "Inheritance Test",
		},
		Timeline: []songfile.TimelineEvent{
			{TimeMS: 0, DurationMS: 297},
			{ChordStr: "E5+"},
			{ChordStr: "A"},
		},
	}

	err := validateAndProcessSong(song)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if song.Timeline[0].DurationMS != 297 {
		t.Errorf("event 0: want DurationMS 297, got %d", song.Timeline[0].DurationMS)
	}
	if song.Timeline[1].DurationMS != 297 {
		t.Errorf("event 1: want DurationMS 297 (inherited), got %d", song.Timeline[1].DurationMS)
	}
	if song.Timeline[1].TimeMS != 297 {
		t.Errorf("event 1: want TimeMS 297, got %d", song.Timeline[1].TimeMS)
	}
	if song.Timeline[2].DurationMS != 297 {
		t.Errorf("event 2: want DurationMS 297 (inherited), got %d", song.Timeline[2].DurationMS)
	}
	if song.Timeline[2].TimeMS != 594 {
		t.Errorf("event 2: want TimeMS 594, got %d", song.Timeline[2].TimeMS)
	}
}
