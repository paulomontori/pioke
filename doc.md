# PioKe: Architecture Overview

> **A lightweight, cross-platform karaoke engine and chord synthesizer built in Go.** Designed for low-spec PCs and single-board computers such as the Raspberry Pi.

This document explains how PioKe works inside. For installation, controls and flags, see the [README](README.md).

---

## 1. Project Overview

PioKe reads a song file, either a MusicXML score (`.musicxml`, `.xml`, `.mxl`), a MIDI karaoke file (`.kar`, `.mid`) or its own JSON/YAML format, and:

1. **Shows synchronized lyrics** in the terminal or in a graphical window.
2. **Synthesizes the music** (guide melody, accompaniment, chords and percussion), with no pre-recorded backing track.
3. **Scores the singer**, optionally, by comparing the microphone recording with the song's melody.

### Key Facts

* **Language:** Go 1.25 or later, with CGO enabled (needed for microphone capture).
* **License:** GNU Affero General Public License v3.0 (AGPL-3.0).
* **Packaged platforms:** Windows x64, Linux x64 and Linux arm64 (64-bit Raspberry Pi). Packages are built and smoke-tested on virtual machines; sound, microphone and performance on real devices still need testing.
* **No packages yet:** macOS, Android and Smart TVs.

---

## 2. System Architecture

```
        Song file (.musicxml / .mxl / .kar / .mid / .json / .yaml)
                             │
                             ▼
                 pkg/song + pkg/parser
                             │ model.Karaoke
                             ▼
    pkg/playback (key, speed, pause, recording, scoring)
          │                  │                    │
          ▼                  ▼                    ▼
      pkg/synth  ──PCM──► pkg/audio           pkg/engine
     (3 timbres)          (Oto v3)  ─position► (10 ms)
                             ▲                    │ events
                         microphone               ▼
                             │                  pkg/ui
                             ▼               (tui and gui)
                        pkg/scoring
```

### Packages

| Package | Responsibility |
| :--- | :--- |
| `pkg/cli` | Command line shared by `main.go` and `cmd/pioke-cli`, including the `score` subcommand. |
| `pkg/cliflags` | Accepts flags before or after positional arguments. |
| `pkg/song` | Scans the songs folder and loads any supported format. |
| `pkg/parser` | Translates every file format into `model.Karaoke`. |
| `pkg/smf` | Reads standard MIDI files, without interpreting them. |
| `pkg/model` | Shared data types: `Karaoke`, the internal song format, and `PlaybackEvent`. |
| `pkg/songfile` | The JSON/YAML file schema: `Song`, `TimelineEvent`, `Syllable`. |
| `pkg/playback` | Runs a session: key and speed changes, countdowns, pause, recording and export. |
| `pkg/party` | The page phones open on the local network: song search, queue, emoji reactions, votes, short videos and controls for whoever is singing. |
| `pkg/voice` | Live voice effects (pitch correction, chorus, reverb) as pure sample processing. `pkg/audio.Monitor` connects it to the microphone and the speakers. |
| `pkg/engine` | Tracks the position and emits it to the UI. |
| `pkg/synth` | Renders the song to PCM with one of three timbres. |
| `pkg/soundfont` | Embedded instrument samples (a reduced Fluid R3 GM), or a custom `.sf2`. |
| `pkg/audio` | Audio output, microphone capture, and WAV/MP3 files. |
| `pkg/scoring` | Pitch detection (YIN) and note-by-note scoring. |
| `pkg/golden` | Test helper: snapshots of what each bundled song produces. |
| `pkg/profile` | Preferences and best scores, stored in `pioke.json`. |
| `pkg/i18n` | Interface language: English texts in the code, with the Portuguese catalog in `pt.go`. |
| `pkg/ui` | The `Renderer` interface, with `tui` (Bubble Tea) and `gui` (Ebitengine) implementations. |

---

## 3. Design Decisions

### One internal format

Each file format has a translator into `model.Karaoke`: melody, lyrics, chords and accompaniment in separate lists, with absolute times. Sound, screens and scoring only know that type, so a new format only needs a translator. `Validate` states the rules a translator must follow. Details are in the [plan](docs/internal-format-plan.md).

### The song is rendered ahead of playback

`pkg/synth` renders the song into a PCM buffer faster than it plays, and playback starts once enough of it is ready (`Stream.WaitPlayable`), which on a slow device means waiting longer. Exported files use the same rendering, so they sound the same, and note timing does not depend on goroutine scheduling or garbage collection.

The volume depends on the loudest moment, which is not known yet when playback starts. PioKe renders only the densest passages first to estimate that peak, and a limiter lowers the volume briefly where the estimate falls short.

### Lyrics follow the audio

The engine ticks every 10 ms and corrects its position against what the audio device has played. Small differences are corrected gradually, and differences above 250 ms at once. If the audio position stops moving for more than 3 seconds, the lyrics continue on the system clock.

### Key and speed are applied to the song

`playback.Options.Arrange` returns a transposed and rescaled copy of the song. Audio, lyrics, chords and scoring all use that copy, so they always agree. This is also why changing key or speed restarts the song.

### Phones talk to a small web server

`pkg/party` serves a static page and a JSON API from the PioKe process, with no external service. Phones poll the state every few seconds, which is enough for a queue and survives phones that sleep. The GUI asks `Party` for the queue and reactions on every frame, so the package knows nothing about the UI. Videos are cut and converted to a sequence of JPEGs by the phone itself, so PioKe needs no video codec.

The server listens on every interface but only answers private addresses, and only when the page was opened by IP, which stops DNS rebinding. Changes need a custom header, which stops other sites from sending requests. Each phone identifies itself with a random code; there are no accounts, so anyone on the network can take part. File paths are never sent to the phones.

### English in the code, translations in catalogs

Interface texts are written in English where they are used and go through `pkg/i18n`, which looks up the Portuguese version when that language is chosen. A missing translation shows the English text, and a test fails for any text without one. Texts in package-level tables are marked with `i18n.N` and translated when shown, and `i18n.Error` translates its message only when it is displayed, so changing the language takes effect at once. The phones' page has its own catalog (`pkg/party/web/pt.js`) and gets the language along with the state.

Values stored on disk or given in flags are never translated.

### Timbres

| Flag value | Synthesis |
| :--- | :--- |
| `real` (default) | Recorded instrument samples, following the score's instruments, dynamics and percussion. |
| `additive` | A fundamental plus decaying harmonics. Lighter on slow computers. |
| `karplus` | Karplus-Strong plucked string. Also light. |

If `real` cannot be prepared, PioKe falls back to `additive`.

---

## 4. Scoring

Each melody note is compared with the voice recorded in its time window:

* **Pitch:** deviation in cents. Singing in another octave is not penalized.
* **Rhythm:** deviation of the note's start.
* **Coverage:** how much of the melody was sung.

| | `easy` | `medium` | `hard` |
| :--- | :--- | :--- | :--- |
| Full pitch score up to | ±40 cents | ±25 cents | ±15 cents |
| Zero pitch score from | ±220 cents | ±160 cents | ±120 cents |
| Timing tolerance | ±500 ms | ±300 ms | ±200 ms |
| Minimum pitch / rhythm for a sung note | 18 / 20 | 6 / 8 | 0 / 0 |
| Generosity | 0.6 | 0.35 | 0.15 |
| Weights (pitch / rhythm / coverage) | 70 / 15 / 15 | 70 / 15 / 15 | 80 / 10 / 10 |

`pkg/scoring/preset.go` is the source of truth for these values.

Scores are generous on purpose: singing badly should not be discouraging, while a score near 100 requires singing really well. `TestSingersGetFairScores` checks the expected ranges with simulated singers. Other rules:

* Points lost on pitch and rhythm in the first 3 seconds of singing are reduced by 20%.
* An interrupted song is scored only up to where it stopped.
* Songs without lyrics are recorded but not scored.
* PioKe warns when the recording seems to contain only the loudspeaker. It cannot separate the loudspeaker from a voice singing along.

---

## 5. Song Formats

**MusicXML** is the most complete option. PioKe reads parts, voices, lyrics, chord symbols, tempo, instruments, percussion, dynamics and ornaments, and follows repeats, endings, D.C., D.S., Coda and Fine.

**MIDI karaoke** (`.kar`, `.mid`) carries lyrics as text events but does not say which track is sung. PioKe picks the track whose notes best match the syllables (`pkg/parser/kar_melody.go`). If none is convincing, the song plays and shows its lyrics but is not scored.

**JSON/YAML** is meant for songs written by hand. The fields are described in the [song creation guide](docs/song_creation_guide.md).

---

## 6. Development

```bash
go vet ./...
go test ./...
```

CI also checks formatting with `gofmt` and runs the tests with the race detector. On Linux without a display, run them under `xvfb-run -a`. The system packages needed to build are listed in the README.

`packaging/build.sh <version>` builds a package for the current system, and `packaging/smoke.sh <version>` checks it. Pushing a `v*` tag builds, checks and publishes all packages; a version with a hyphen, such as `v0.1.0-beta.1`, is published as a pre-release.

---

## 7. License

PioKe is licensed under the **GNU Affero General Public License v3.0 (AGPL-3.0)**. Anyone may use, modify and distribute it. Distributed modified versions must stay under the same license, with source available, and so must modified versions that users interact with over a network. See [`LICENSE`](LICENSE) for the full terms.
