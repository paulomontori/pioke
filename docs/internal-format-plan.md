# Plan: PioKe's internal format and reading .kar

> **Status: implemented.** Reading `.kar` was checked with 5,198 real files (see "Real collection"). The decisions made are at the end.

## Goal

Play `.kar` files directly, without converting them to MusicXML first. For that, each file format gets a translator to a single type, `model.Karaoke`, and the rest of PioKe only knows that type.

```
file               reading              translation         single type

.musicxml .mxl ──► mxScorePartwise ──► fromMusicXML ──┐
.kar .mid ───────► smf.File ─────────► fromKar ───────┼──► model.Karaoke ──► sound, screen, score
.json .yaml ─────► model.Song ───────► fromSong ──────┘
```

Reading and translation are separate on purpose. Reading only understands the file and fails if it is corrupted. Translation decides what is melody, lyrics and accompaniment.

## Previous situation

(Before this work.) There was already a common type, `model.Song`: the MusicXML parser fills it in, and sound, screen and score read from it. It has two roles, the schema of the JSON/YAML files and the in-memory model, and that gets in the way:

| Limit of `model.Song` | Consequence |
| :--- | :--- |
| Notes tied to an event, with times relative to it | The event is a measure in MusicXML and a piece of a word in some JSON files. `.kar` has nothing equivalent |
| One chord per event | In a measure with two chords, the screen only shows one |
| Lyrics and melody in the same item (`Syllable`) | In `.kar` they come separately, and there may be lyrics without an identifiable melody |
| No line breaks | `.kar` brings the right breaks, which would be lost |
| No tracks or controls | MIDI volume, pan, pedal and pitch bend would be lost |
| Pitch as text (`"G4"`) | Each use converts it again to a frequency or number |
| Repeated fields (`Title` and `Metadata.Title`, `ChordStr` and `Chord`, `Lyric` and `Lyrics`) | Each reader has to know which one is valid |

`model.Song` continues to exist, only as the schema of the JSON/YAML files. No song file has to change.

## Type 1: `model.Karaoke` (new)

It lives in `pkg/model/karaoke.go`, which is the reference if this document diverges.

```go
// Karaoke is the song ready to play, sing and score, the same for any source format.
// All times are absolute, in ms from the start of the song.
type Karaoke struct {
	Title, Artist string
	Key           string // e.g. "Am"; empty if unknown
	TimeSig       string // e.g. "3/4"; empty if unknown
	DurationMS    int64  // where the song ends; covers everything else

	Tempos []Tempo // in order; the first applies from 0. Empty if unknown
	Melody []Note  // what is sung; empty = the song is not scored
	// MelodyProgram is the General MIDI instrument (1 to 128) that plays the melody in a song without
	// lyrics; 0 = not given.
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

// Note is a sounding note. Ties already arrive joined into a single note.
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
	Notes    []Note    // in order of start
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
```

The types of the JSON/YAML files (`Song`, `Syllable`, `ChordEvent` etc.) are in `pkg/songfile`.

### Rules

Every translator delivers them, and a `Validate()` checks them in the tests:

1. Lists in order of `StartMS`, with no negative time or zero duration.
2. The notes of `Melody` do not overlap.
3. `Note.Syllable` is -1 or a valid index of `Lyrics`.
4. `DurationMS` covers the end of everything, not just of the last item.
5. Times are rounded from the absolute position, so that the error does not build up.

`Chord.Sounds` preserves a current rule: the chord sounds in parts without melody or accompaniment, but where there is a melody it only appears on screen. Without the guide melody and without accompaniment, every chord sounds.

## Type 2: MusicXML (exists)

The `mx*` types in `pkg/parser/musicxml.go` stay as they are. Only the last step changes: `timelineBuilder` now builds `Karaoke`. The choice of melody, the order of the repeats, the verses, the ornaments and the dynamics stay the same.

| MusicXML | `Karaoke` |
| :--- | :--- |
| Voice with the most lyrics | `Melody` and `Lyrics` |
| Other voices | `Tracks`, one per part and instrument |
| Percussion | `Track` with `Drums` |
| `<harmony>` | `Chords`, one item per change |
| `<sound tempo>` and metronome | `Tempos`, already in the order the song plays |
| Tied notes | A single `Note` |

MusicXML as read today does not give line breaks, so the screen still breaks by width.

## Type 3: `.kar` (new)

A `.kar` is a standard MIDI file (SMF) with the lyrics in text events. The reader is in `pkg/smf` and also serves `.mid`.

```go
// File is the MIDI file as written: times in ticks, with no musical interpretation.
type File struct {
	Format   int // 0 or 1
	Division Division
	Tracks   []Track
}

// Division says how much a tick is worth: per quarter note or, if FramesPerSecond > 0, per SMPTE frame.
type Division struct {
	TicksPerQuarter int
	FramesPerSecond float64
	TicksPerFrame   int
}

type Track struct{ Events []Event }

// Event is a channel message or a meta event, never both.
type Event struct {
	Tick    int64 // absolute
	Status  byte  // 0x80 to 0xEF; 0xFF = meta event
	Channel int   // 0 to 15
	Data    [2]byte
	Meta    byte   // type of the meta event
	Payload []byte // raw bytes: the text encoding is decided in the translation
}
```

### Reading (`pkg/smf`)

* `MThd` and `MTrk` blocks; unknown blocks are skipped.
* Formats 0 and 1. Format 2 (independent sequences) gives a clear error.
* Variable-length numbers, *running status* and SysEx (skipped).
* Sizes checked before allocating: a corrupted file gives an error, never a *panic*. It will have a *fuzzing* test.

Proposal: write the reader, without a new dependency. The format is small and stable, and we need the raw texts to handle the encoding.

### Translation (`fromKar`)

| `.kar` | `Karaoke` |
| :--- | :--- |
| *Set Tempo* (`FF 51`) of every track | `Tempos` and the conversion from ticks to ms. Without any, 120 BPM |
| *Time Signature* (`FF 58`), *Key Signature* (`FF 59`) | `TimeSig`, `Key` |
| `@T` text | The 1st is `Title`, the 2nd is `Artist`. Without it, the title comes from the file name |
| Other texts with `@` (`@K`, `@L`, `@I`...) | Ignored |
| Text (`FF 01`) or *Lyric* (`FF 05`) | `Lyrics` |
| `\` at the start of the text | `PageBreak` |
| `/` at the start of the text, or CR/LF | `LineBreak` |
| Channel 10 | `Track` with `Drums` |
| Other channels | One `Track` per track and channel pair |
| *Program Change*, CC 7, 10, 11 and 64, *Pitch Bend* | `Controls` |
| Note chosen as the melody | `Melody`, out of `Tracks` so that it does not sound doubled |

`@T` is a convention, not a standard, and some files swap title and artist. PioKe removes decoration such as `>>> <<<`, ignores authorship credits and uses the file name, almost always "Artist - Title", to decide the order and fill in what is missing. Without it, a title `A - B` is read as title and artist, the most common order.

**Lyrics.** If there are lyrics in `FF 01` and `FF 05`, or in several tracks, the sequence with the most syllables is used, so that nothing appears twice. In a `.mid` without the `@` marks, a few `FF 01` texts are credits, not lyrics. Files without spaces use the hyphen at the end of the syllable to say that the word goes on.

**Encoding.** The file does not say which one it uses. Rule: UTF-8 if every text is valid, otherwise Windows-1252, which covers Portuguese. `golang.org/x/text` is already a dependency.

**Syllable duration.** Up to the end of the last note linked to it. Without a melody, up to the next syllable, with a ceiling so that it does not stay lit during an instrumental part.

### How to find the melody

This is the hardest part: MIDI does not say which track is the sung one. Each track and channel pair, apart from percussion, gets a score:

| Signal | Weight |
| :--- | :--- |
| Syllables with a note starting along with them (short tolerance) | High |
| Notes with a syllable starting along with them | High |
| One note at a time | Medium |
| Suggestive track name (voz, vocal, melodia, lead) | Medium |
| Average pitch in the range of the voice | Low |

The first two complete each other: a hi-hat or arpeggio follows every syllable, but has too many notes; a bass has few notes, but does not follow the lyrics.

If no track reaches the minimum, the song plays and shows the lyrics, but **is not scored**. Rating the singing against the wrong track would be worse. The phrases the chosen track plays away from the lyrics, such as introductions, are also left out of the score and go back to the accompaniment. The values are in `pkg/parser/kar_melody.go`. In the repository's scores written as `.kar`, with no track names and with the lyrics up to 60 ms off, the choice gets all of them right; for real files, see "Real collection".

## JSON/YAML

`fromSong` receives the result of the current validation:

* `syllables` become `Lyrics` and, if they have `pitch`, `Melody`.
* Syllables without `pitch` stay only in `Lyrics`, and the chord of that part gets `Sounds`, because today it is what plays there.
* `lyric` without `syllables` becomes a `Syllable` with the duration of the event.
* `"[INTRO]"` becomes a `Section`, and consecutive repeats become a single one.
* `accompaniment` becomes `Tracks`, one per instrument.
* `tied` joins the notes.
* Whatever breaks the rules is fixed: items out of order are sorted, notes without a duration or a known pitch are dropped, and a melody note ends where the next one starts.

## What changes in each package

| Package | Change |
| :--- | :--- |
| `pkg/model` | Gains `Karaoke`; `PlaybackEvent` loses `ActiveEvent` and carries only position and state |
| `pkg/songfile` (new) | Receives `Song` and the JSON/YAML types |
| `pkg/smf` (new) | MIDI reader |
| `pkg/parser` | Translators; `ParseMusicXML` returns `Karaoke` |
| `pkg/song` | A single table from extension to reader, also used by `Scan`. Today the list is repeated in three places |
| `pkg/synth` | Reads `Melody`, `Tracks` and `Chords`; the `real` timbre applies `Controls` |
| `pkg/scoring` | `ExtractReferenceNotes` reads `Melody` almost directly |
| `pkg/playback` | `Arrange` gets simpler: it adds semitones and scales times. Percussion does not change key. `Until` cuts `Melody`. `Scorable` now requires lyrics **and** melody: today lyrics are enough |
| `pkg/engine` | Only controls time; whoever needs the current chord or syllable looks it up in `Karaoke` by position |
| `pkg/ui` | The GUI respects `Break` and still breaks by width. The TUI now shows lines, not measures |

**What does not change:** existing files, command line options, scoring criteria, `pioke.json` and old recordings, which keep the path of the song and can be rated again.

## Steps

Each step is a PR with the tests passing. Steps 1 to 4 do not change what people hear, apart from what is indicated.

1. **Safety net.** For each song in `songs/` and `examples/`, keep a snapshot of the notes that go to the synthesizer, of the reference notes and of the lyrics with their times. The following steps compare with it. **Done:** `pkg/golden` and the `TestGolden*` tests; `PIOKE_UPDATE_GOLDEN=1` accepts an intentional change.
2. **New type.** Move `Song` to `pkg/songfile`, create `Karaoke`, `Validate` and `fromSong`. MusicXML goes through `fromSong` provisionally. **Done:** `parser.FromSong`; the `*Karaoke*` tests check that melody, lyrics, chords and accompaniment of the repository's songs come out the same through both types.
3. **Consumers.** Migrate `scoring`, `synth`, `playback`, `engine` and `ui` to `Karaoke`. **Done.**
4. **Direct MusicXML.** `timelineBuilder` builds `Karaoke`. Expected difference: every chord of the measure appears on screen. **Done.**
5. **MIDI reader.** `pkg/smf`, with corrupted file and *fuzzing* tests. **Done.**
6. **`.kar` translator.** Lyrics, tempo, tracks and choice of the melody. At the end of this step `.kar` plays and is scored. **Done.**
7. **Controls.** Volume, pan, pedal and pitch bend in the `real` timbre. **Done.** With more than 15 instruments, PioKe uses a second synthesizer.
8. **Finishing touches.** README, `doc.md`, CHANGELOG and an example `.kar` in the public domain. **Done.** The example is in `examples/`, so as not to repeat a song in the package's list.

## `.kar` tests

The test files will be generated by code from songs in the public domain, so that the repository does not receive copyrighted material. Cases:

* Formats 0 and 1, *running status*, tempo change in the middle.
* Lyrics in `FF 01`, in `FF 05` and in both.
* Accents in UTF-8 and Windows-1252.
* An obvious melody, a melody without a track name and a file without a melody.
* A song from `songs/` written as `.kar`, which must give the same reference notes as the MusicXML.

## Real collection

Reading was measured on 5,198 `.kar` files without repeats, 4,331 in English and 867 in Portuguese, which are not in the repository.

| | Before | After |
| :--- | ---: | ---: |
| Files read | 5,162 | 5,198 |
| Scored | 4,991 | 4,974 |
| Title and artist equal to those in the file name | 2,645 | 4,906 |

* Fewer songs are scored on purpose: 47 in which the chosen track was almost always a piano, guitar or bass are no longer scored. In 30 the melody is now found.
* In 1,861 songs in English, a single track has the name of a voice or melody. The choice matches it in 1,804 (97%). In the others, the name is usually that of a keyboard effect, such as "SpaceVox", or of the second voice.
* In 93 songs the melody now covers more syllables, almost always because the voices of a duet were joined.
* Some files have, after the last track, leftovers from another song. The track count in the header is what matters.

## Risks

| Risk | Answer |
| :--- | :--- |
| Wrong melody | Minimum confidence and, if needed, manual choice (see decision 2) |
| Regression in what already works | Snapshots from step 1 |
| The built-in SoundFont is reduced and replaces instruments with similar ones | It already happens in MusicXML, and `-soundfont` solves it. It may be more noticeable in `.kar`, which uses more instruments |
| Files with many notes going over the limit of 160 voices | Measure with real files, including on the Raspberry Pi |
| Melody notes ahead of or behind the lyrics | Tolerance in the association; the time of the note rules |

## Decisions

Made on 2026-12-23:

1. **The internal format stays only in memory.** JSON/YAML already plays the role of a file, and a new format would have to be kept compatible.
2. **The choice of melody starts as automatic only.** After measuring the errors with real files, we decide whether an option such as `-melody-track` is worth it.
3. **`.mid` is also accepted.** The reader is the same, and without lyrics the file plays as an instrumental.
4. **The `.kar` to MusicXML converter stays out of PioKe**, as a tool for those who want to edit the score. If it already picks the melody well, that logic is worth reusing in step 6.
