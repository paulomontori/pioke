package model

import (
	"errors"
	"fmt"

	"pioke/pkg/i18n"
)

// Karaoke is a song ready to play, sing and score, the same for every source format. All times are
// absolute, in ms from the start of the song.
type Karaoke struct {
	Title, Artist string
	Key           string // e.g. "Am"; empty if unknown
	TimeSig       string // e.g. "3/4"; empty if unknown
	DurationMS    int64  // where the song ends; covers everything else

	Tempos []Tempo // in order; the first one applies from 0. Empty if unknown
	Melody []Note  // what is sung; empty = the song can't be scored
	// MelodyProgram is the General MIDI instrument (1 to 128) that plays the melody of a song
	// without lyrics; 0 = not given.
	MelodyProgram int
	Lyrics        []Syllable // the lyrics, with or without a melody
	Chords        []Chord
	Sections      []Section // marked parts, such as the introduction
	Tracks        []Track   // the accompaniment
}

type Tempo struct {
	StartMS int64
	BPM     float64
}

// Note is a note that sounds. Tied notes have already been joined into a single one.
type Note struct {
	StartMS, DurationMS int64
	Key                 int // MIDI number, 60 = C4; in Track.Drums, the percussion piece
	Velocity            int // 1 to 127
	Syllable            int // only in Melody: index in Lyrics, or -1 if the note has no text
}

// Syllable is a piece of the lyrics. The space between words comes at the end of Text.
type Syllable struct {
	StartMS, DurationMS int64
	Text                string
	Break               Break // break before this syllable
}

type Break int

const (
	NoBreak   Break = iota
	LineBreak       // starts a line
	PageBreak       // starts a screen
)

type Chord struct {
	StartMS, DurationMS int64
	Name                string // e.g. "D7/F#"
	Sounds              bool   // plays even with the guide melody on: there is no other sound in this part
}

type Section struct {
	StartMS, DurationMS int64
	Name                string // as shown on screen, e.g. "[INTRO]"
}

// Track is a line of the accompaniment, with a single instrument at a time.
type Track struct {
	Name     string
	Program  int // General MIDI, 1 to 128, at the start of the track; 0 in Drums
	Drums    bool
	Notes    []Note    // by start time
	Controls []Control // in order; only the "real" timbre uses them
}

// Control changes how the track sounds from a given moment on.
type Control struct {
	StartMS int64
	Kind    ControlKind
	Value   int
}

type ControlKind int

const (
	ProgramChange ControlKind = iota // 1 to 128
	Volume                           // CC 7, 0 to 127
	Expression                       // CC 11, 0 to 127
	Pan                              // CC 10, 0 to 127, 64 = center
	Sustain                          // CC 64, 0 to 127
	PitchBend                        // -8192 to 8191
	BendRange                        // semitones, 2 by default
)

// Validate checks the rules that every format translator has to follow. The consumers rely on them
// and do not check again.
func (k *Karaoke) Validate() error {
	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	// span checks an item of an ordered list and returns its start, for the next one.
	span := func(list string, i int, previous, start, duration int64) int64 {
		switch {
		case start < 0:
			fail(i18n.T("%s[%d]: starts at %d ms"), list, i, start)
		case start < previous:
			fail(i18n.T("%s[%d]: out of order"), list, i)
		case duration <= 0:
			fail(i18n.T("%s[%d]: lasts %d ms"), list, i, duration)
		case start+duration > k.DurationMS:
			fail(i18n.T("%s[%d]: ends at %d ms, after the end of the song (%d ms)"), list, i, start+duration, k.DurationMS)
		}
		return start
	}
	note := func(list string, i int, n Note) {
		if n.Key < 0 || n.Key > 127 {
			fail(i18n.T("%s[%d]: key %d"), list, i, n.Key)
		}
		if n.Velocity < 1 || n.Velocity > 127 {
			fail(i18n.T("%s[%d]: velocity %d"), list, i, n.Velocity)
		}
	}

	if k.Title == "" {
		errs = append(errs, i18n.Error("no title"))
	}
	if k.MelodyProgram < 0 || k.MelodyProgram > 128 {
		fail(i18n.T("melody instrument %d"), k.MelodyProgram)
	}
	at := int64(0)
	for i, t := range k.Tempos {
		if i == 0 && t.StartMS != 0 || t.StartMS < at || t.BPM <= 0 {
			fail("Tempos[%d]: %+v", i, t)
		}
		at = t.StartMS
	}

	at = 0
	for i, n := range k.Melody {
		start := n.StartMS
		at = span("Melody", i, at, start, n.DurationMS)
		note("Melody", i, n)
		if i > 0 && k.Melody[i-1].StartMS+k.Melody[i-1].DurationMS > start {
			fail(i18n.T("Melody[%d]: starts before the previous one ends"), i)
		}
		if n.Syllable < -1 || n.Syllable >= len(k.Lyrics) {
			fail(i18n.T("Melody[%d]: syllable %d does not exist"), i, n.Syllable)
		}
	}
	at = 0
	for i, s := range k.Lyrics {
		at = span("Lyrics", i, at, s.StartMS, s.DurationMS)
		if s.Text == "" {
			fail(i18n.T("Lyrics[%d]: no text"), i)
		}
	}
	at = 0
	for i, c := range k.Chords {
		at = span("Chords", i, at, c.StartMS, c.DurationMS)
		if c.Name == "" {
			fail(i18n.T("Chords[%d]: no name"), i)
		}
	}
	at = 0
	for i, s := range k.Sections {
		at = span("Sections", i, at, s.StartMS, s.DurationMS)
	}

	for ti, t := range k.Tracks {
		list := fmt.Sprintf("Tracks[%d]", ti)
		if !t.Drums && (t.Program < 1 || t.Program > 128) {
			fail(i18n.T("%s: instrument %d"), list, t.Program)
		}
		at = 0
		for i, n := range t.Notes {
			at = span(list, i, at, n.StartMS, n.DurationMS)
			note(list, i, n)
		}
		at = 0
		for i, c := range t.Controls {
			if c.StartMS < at {
				fail(i18n.T("%s: control %d out of order"), list, i)
			}
			at = c.StartMS
		}
	}
	return errors.Join(errs...)
}
