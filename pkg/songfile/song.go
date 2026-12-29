// Package songfile describes PioKe's JSON and YAML song files.
//
// They are only what is written in the file: parser.FromSong translates Song into model.Karaoke,
// which is what the rest of PioKe uses.
package songfile

import (
	"time"
)

// Song is the content of a JSON or YAML song file
type Song struct {
	Metadata Metadata        `json:"metadata" yaml:"metadata"`
	Title    string          `json:"title,omitempty" yaml:"title,omitempty"`
	Artist   string          `json:"artist,omitempty" yaml:"artist,omitempty"`
	BPM      int             `json:"bpm,omitempty" yaml:"bpm,omitempty"`
	Key      string          `json:"key,omitempty" yaml:"key,omitempty"`
	TimeSig  string          `json:"time_signature,omitempty" yaml:"time_signature,omitempty"`
	Timeline []TimelineEvent `json:"timeline" yaml:"timeline"`
}

// DefaultEventDurationMS is the duration assumed for an event that does not give DurationMS.
const DefaultEventDurationMS = 2000

// Metadata holds the general information about the song
type Metadata struct {
	Title   string `json:"title,omitempty" yaml:"title,omitempty"`
	Artist  string `json:"artist,omitempty" yaml:"artist,omitempty"`
	BPM     int    `json:"bpm,omitempty" yaml:"bpm,omitempty"`
	Key     string `json:"key,omitempty" yaml:"key,omitempty"`
	TimeSig string `json:"time_signature,omitempty" yaml:"time_signature,omitempty"`
}

// TimelineEvent is a synchronized event on the timeline
type TimelineEvent struct {
	Timestamp    string        `json:"timestamp,omitempty" yaml:"timestamp,omitempty"` // e.g. "01:23.45"
	TimeMS       int64         `json:"time_ms,omitempty" yaml:"time_ms,omitempty"`     // time in ms
	DurationMS   int64         `json:"duration_ms,omitempty" yaml:"duration_ms,omitempty"`
	Duration     time.Duration `json:"-" yaml:"-"`
	Lyric        string        `json:"lyric,omitempty" yaml:"lyric,omitempty"`
	ChordStr     string        `json:"chord,omitempty" yaml:"chord,omitempty"`
	Lyrics       *LyricLine    `json:"lyrics,omitempty" yaml:"lyrics,omitempty"`
	Chord        *ChordEvent   `json:"chord_obj,omitempty" yaml:"chord_obj,omitempty"`
	Velocity     int           `json:"velocity,omitempty" yaml:"velocity,omitempty"`
	Articulation string        `json:"articulation,omitempty" yaml:"articulation,omitempty"`
	Syllables    []Syllable    `json:"syllables,omitempty" yaml:"syllables,omitempty"`
	// Accompaniment lists notes of other simultaneous voices (e.g. the bass of a guitar score) that
	// sound along with Syllables: same time base (offset relative to the start of the event), but
	// no lyrics.
	Accompaniment []Syllable `json:"accompaniment,omitempty" yaml:"accompaniment,omitempty"`
}

// Syllable is a sung syllable with advanced properties
type Syllable struct {
	Text       string `json:"text" yaml:"text"`
	OffsetMS   int64  `json:"offset_ms" yaml:"offset_ms"`
	DurationMS int64  `json:"duration_ms" yaml:"duration_ms"`
	Pitch      string `json:"pitch,omitempty" yaml:"pitch,omitempty"`
	// Tied says that this is the continuation of the previous note (a tie across the bar line): the
	// sound goes on without a new attack and the two count as a single note.
	Tied bool `json:"tied,omitempty" yaml:"tied,omitempty"`

	// Program is the General MIDI instrument (1 to 128) that plays the note; 0 = not given.
	Program int `json:"program,omitempty" yaml:"program,omitempty"`
	// Velocity is how hard the note is played (1 to 127); 0 = not given.
	Velocity int `json:"velocity,omitempty" yaml:"velocity,omitempty"`
	// Drum is the General MIDI percussion piece (e.g. 38 = snare) of an unpitched note; 0 = regular
	// note.
	Drum int `json:"drum,omitempty" yaml:"drum,omitempty"`
}

// LyricLine is a line or word of the lyrics and its time
type LyricLine struct {
	Text      string `json:"text" yaml:"text"`
	Syllables []Word `json:"syllables,omitempty" yaml:"syllables,omitempty"`
}

// Word is for detailed karaoke synchronization
type Word struct {
	Text      string `json:"text" yaml:"text"`
	Timestamp string `json:"timestamp" yaml:"timestamp"`
}

// ChordEvent is a chord being played
type ChordEvent struct {
	Name     string `json:"name" yaml:"name"`         // e.g. "Cmaj7", "Am"
	Duration string `json:"duration" yaml:"duration"` // e.g. "1b" (1 beat), "2s" (2 seconds)
}
