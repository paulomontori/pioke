package parser

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"pioke/pkg/i18n"
	"pioke/pkg/songfile"

	"gopkg.in/yaml.v3"
)

// ParseSong reads a file (.json or .yaml), validates its structure, converts time marks and loads
// it into memory.
func ParseSong(filePath string) (*songfile.Song, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, i18n.Errorf("error reading the song file: %w", err)
	}

	ext := strings.ToLower(filepath.Ext(filePath))
	var s songfile.Song

	switch ext {
	case ".json":
		if err := json.Unmarshal(data, &s); err != nil {
			return nil, i18n.Errorf("error decoding the JSON: %w", err)
		}
	case ".yaml", ".yml":
		if err := yaml.Unmarshal(data, &s); err != nil {
			return nil, i18n.Errorf("error decoding the YAML: %w", err)
		}
	default:
		return nil, i18n.Errorf("unsupported file format: %s", ext)
	}

	if err := validateAndProcessSong(&s); err != nil {
		return nil, i18n.Errorf("error validating and processing the song: %w", err)
	}

	return &s, nil
}

// validateAndProcessSong validates required fields and converts timestamps to time.Duration
func validateAndProcessSong(s *songfile.Song) error {
	if s.Title == "" && s.Metadata.Title != "" {
		s.Title = s.Metadata.Title
	}
	if s.Artist == "" && s.Metadata.Artist != "" {
		s.Artist = s.Metadata.Artist
	}

	if s.Title == "" && s.Metadata.Title == "" {
		return i18n.Errorf("the required metadata 'title' is missing")
	}

	// Promotes the other nested metadata to the root, which is where the rest of the app reads them
	if s.BPM == 0 {
		s.BPM = s.Metadata.BPM
	}
	if s.Key == "" {
		s.Key = s.Metadata.Key
	}
	if s.TimeSig == "" {
		s.TimeSig = s.Metadata.TimeSig
	}
	bpm := s.BPM
	timeSig := s.TimeSig

	// Sets the default beats per measure (4/4)
	beatsPerMeasure := 4
	if timeSig != "" {
		parts := strings.Split(timeSig, "/")
		if len(parts) >= 1 {
			if b, err := strconv.Atoi(parts[0]); err == nil && b > 0 {
				beatsPerMeasure = b
			}
		}
	}

	// Computes the default duration of 1 measure (beatsPerMeasure beats) from the BPM
	var defaultDurationMS int64 = 2000
	if bpm > 0 {
		beatDurationMS := 60000.0 / float64(bpm)
		defaultDurationMS = int64(math.Round(beatDurationMS * float64(beatsPerMeasure)))
	}

	// Step 1: Convert all explicit Timestamps to TimeMS
	for i := range s.Timeline {
		event := &s.Timeline[i]
		if event.TimeMS == 0 && event.Timestamp != "" {
			d, err := parseTimestamp(event.Timestamp)
			if err != nil {
				return i18n.Errorf("event %d: timestamp %q: %w", i+1, event.Timestamp, err)
			}
			event.TimeMS = d.Milliseconds()
		}
	}

	// Step 2: Compute missing TimeMS and DurationMS
	var accumulatedTimeMS int64 = 0
	for i := range s.Timeline {
		event := &s.Timeline[i]

		// If TimeMS is 0 and it is not the first event, there was no timestamp. Assume it starts
		// right after the previous event.
		if event.TimeMS == 0 && i > 0 {
			event.TimeMS = accumulatedTimeMS
		}

		// If the duration was not set, try to infer it
		if event.DurationMS <= 0 {
			// 1. Try to infer it from the start of the next event (if its TimeMS was set
			// explicitly)
			if i+1 < len(s.Timeline) {
				nextEvent := &s.Timeline[i+1]
				if nextEvent.TimeMS > event.TimeMS {
					event.DurationMS = nextEvent.TimeMS - event.TimeMS
				}
			}

			// 2. If there is still none, inherit the duration of the previous event (common in
			// sequencers)
			if event.DurationMS <= 0 && i > 0 {
				event.DurationMS = s.Timeline[i-1].DurationMS
			}

			// 3. If there is still no duration (e.g. a first event with nothing), use the BPM
			// default
			if event.DurationMS <= 0 {
				event.DurationMS = defaultDurationMS
			}
		}

		// Fills in Duration (time.Duration) with TimeMS (used as the start time in the system)
		event.Duration = time.Duration(event.TimeMS) * time.Millisecond

		// Fills in the Timestamp string if it is empty (useful for the UI)
		if event.Timestamp == "" {
			totalSeconds := event.TimeMS / 1000
			mins := totalSeconds / 60
			secs := float64(event.TimeMS%60000) / 1000.0
			event.Timestamp = fmt.Sprintf("%02d:%05.3f", mins, secs)
		}

		// Makes sure that the Chord object is filled in for the synthesizer
		if event.ChordStr != "" && event.Chord == nil {
			event.Chord = &songfile.ChordEvent{
				Name:     event.ChordStr,
				Duration: fmt.Sprintf("%dms", event.DurationMS),
			}
		}

		// Updates the accumulated time for the next event
		accumulatedTimeMS = event.TimeMS + event.DurationMS
	}

	return nil
}

// parseTimestamp converts time formats such as "01:23.45" or "12.34" to time.Duration
func parseTimestamp(ts string) (time.Duration, error) {
	parts := strings.Split(ts, ":")
	var minutes float64
	var seconds float64
	var err error

	if len(parts) == 2 {
		minutes, err = strconv.ParseFloat(parts[0], 64)
		if err != nil {
			return 0, i18n.Errorf("invalid minutes: %w", err)
		}
		seconds, err = strconv.ParseFloat(parts[1], 64)
		if err != nil {
			return 0, i18n.Errorf("invalid seconds: %w", err)
		}
	} else if len(parts) == 1 {
		seconds, err = strconv.ParseFloat(parts[0], 64)
		if err != nil {
			return 0, i18n.Errorf("invalid seconds: %w", err)
		}
	} else {
		return 0, i18n.Errorf("unknown timestamp format")
	}

	totalSeconds := (minutes * 60) + seconds
	return time.Duration(totalSeconds * float64(time.Second)), nil
}
