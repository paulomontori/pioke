# PioKe 🎤🎶

> **Interactive Real-Time Karaoke Engine & Chord Synthesizer built in Go.**

PioKe is a lightweight, cross-platform karaoke engine and real-time chord synthesizer written in Go. It is designed to run with very low CPU and memory use on low-cost computers, the Raspberry Pi, Smart TVs and embedded systems. The interface is available in English and Portuguese.

---

## 🚀 Features

* **Song file parsing:** supports **MusicXML** (`.musicxml`, `.xml` and `.mxl`), **MIDI karaoke** (`.kar` and `.mid`), **JSON** and **YAML**.
* **High-precision synchronization engine:** a 10 ms playback loop that follows the actual position of the audio, so the lyrics do not drift from the sound.
* **Polyphonic audio synthesizer with selectable timbre:** musical frequencies are computed from A4 tuning (440 Hz), with an attack/release envelope to avoid choppiness between neighboring notes. There are three timbres, chosen at run time (`-timbre` flag): **real** (recorded instruments, each part with the one the score asks for, including drums; the default), **additive** (fundamental + harmonics with decreasing weights) and **Karplus-Strong** (plucked string).
* **Score interpretation:** in MusicXML files, dynamics (p, f, crescendo, accents), grace notes, trills, mordents, turns, tremolos, arpeggios and staccato.
* **Cross-platform audio pipeline:** the song starts playing right away, with the sound always generated ahead, and is played as PCM through **Oto v3** (`github.com/ebitengine/oto/v3`), so what you hear is the same as the exported file.
* **Decoupled UI layer:** a `Renderer` interface in the `pkg/ui` package, with two implementations: terminal (TUI, with Bubble Tea) and graphical window (GUI, with Ebitengine).
* **Singing score:** with the microphone on, the score appears at the end of the song, even if it is interrupted. The **YIN** pitch detector compares the singing with the melody, note by note, in pitch, rhythm and coverage, with 3 difficulty levels (`easy`/`medium`/`hard`). Saved recordings can be rated again with the `score` subcommand.
* **Adjustable key and speed:** sound, chords, lyrics and score follow the change.
* **Requests from phones:** a QR code on the screen opens a page on the local network, where the audience searches for songs, joins the queue, sends emojis and short videos and scores whoever is singing, who controls their own song from their phone.
* **Voice effects:** the microphone voice comes out of the speakers with Reverb, Chorus, subtle pitch correction or Autotune, which pull the singing to the notes of the song.
* **Export:** saves the song as MP3 or WAV.
* **English and Portuguese:** the window, the terminal, the phones' page and the messages follow the chosen language.
* **Modular architecture:** clean separation between the packages `pkg/model`, `pkg/parser`, `pkg/engine`, `pkg/synth`, `pkg/audio`, `pkg/scoring`, `pkg/playback`, `pkg/song` and `pkg/ui`.

---

## 🛠️ System Architecture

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

The details of each package are in [`doc.md`](doc.md).

---

## 📁 Project Structure

```
.
├── main.go                # Entry point (the same program as cmd/pioke-cli)
├── cmd/
│   ├── pioke-cli/         # Alternative entry point
│   └── _debug_mxl/        # Development tool to inspect scores
├── docs/
│   ├── internal-format-plan.md # How the internal song format and .kar support were designed
│   └── song_creation_guide.md  # How to write songs in JSON/YAML
├── examples/              # Example files of the formats
├── packaging/             # Building and checking the ready-made packages
├── pkg/
│   ├── audio/             # Audio output, microphone and WAV/MP3 files
│   ├── cli/               # Command line shared by the entry points
│   ├── cliflags/          # Reads flags in any position
│   ├── engine/            # Playback engine and event emission
│   ├── golden/            # Snapshots of the songs, used by the tests
│   ├── i18n/              # Interface language, with the Portuguese catalog (pt.go)
│   ├── model/             # Internal song format (Karaoke) and playback events
│   ├── parser/            # Translates MusicXML, .kar/.mid and JSON/YAML to the internal format
│   ├── party/             # The phones' page: song queue, votes, videos and controls
│   ├── playback/          # Orchestrates playback, key, speed, recording and export
│   ├── profile/           # Preferences and records saved in pioke.json
│   ├── scoring/           # Singing score: pitch detection (YIN) and note-by-note rating
│   ├── smf/               # MIDI file reader
│   ├── song/              # Library: scans the songs folder and loads each format
│   ├── songfile/          # Structure of the JSON/YAML files
│   ├── soundfont/         # Instrument samples of the real timbre
│   ├── voice/             # Live voice effects: pitch correction, chorus and reverb
│   ├── synth/             # The three timbres, chords, transposition and mixing
│   └── ui/                # UI abstraction, with terminal (tui) and graphical window (gui)
├── songs/                 # Example songs and their credits
├── CHANGELOG.md           # What changed in each version
├── doc.md                 # Architecture of the project
├── tasks.md               # Specification, already completed, of the format with syllables
├── go.mod                 # Go dependencies
└── README.md              # Main documentation of the repository
```

---

## 📄 Song File Format

The simplest way is to use a MusicXML score or a `.kar` file. You can also write the song in JSON or YAML:

```json
{
  "title": "Marcha Soldado",
  "artist": "Tradicional brasileira",
  "bpm": 120,
  "key": "C",
  "time_signature": "2/4",
  "timeline": [
    {
      "time_ms": 0,
      "duration_ms": 1000,
      "chord": "C",
      "lyric": "Marcha, sol",
      "syllables": [
        { "text": "Mar", "offset_ms": 0, "duration_ms": 500, "pitch": "G4" },
        { "text": "cha, ", "offset_ms": 500, "duration_ms": 250, "pitch": "G4" },
        { "text": "sol", "offset_ms": 750, "duration_ms": 250, "pitch": "E4" }
      ]
    }
  ]
}
```

Only `title` is required. Without `syllables` with `pitch`, the song plays the chords and shows the lyrics, but is not scored. All the fields are in the [song creation guide](docs/song_creation_guide.md).

---

## 💻 How to Run

### Ready-made version

Download the package for your system from the [releases](https://github.com/paulomontori/pioke/releases) page, extract it and open `pioke`. There are packages for Windows, Linux and Raspberry Pi (64-bit), and none of them needs Go. The current version, `v0.1.0-beta.5`, is a test version. To build a package on your computer, use `packaging/build.sh v1.0.0`; a `v*` tag on GitHub builds, checks and publishes all of them.

The rest of this section is for those who run from the source code.

### Requirements
* **Go 1.25** or later installed.
* C compiler (`gcc`) with CGO enabled. On Linux, also the audio and video development packages: `sudo apt install libasound2-dev libgl1-mesa-dev libxrandr-dev libxcursor-dev libxinerama-dev libxi-dev libxxf86vm-dev`.
* A configured audio output device.

### Running the application
To play the default example song in the terminal:

```bash
go run main.go
```

Or give a song file of your own:

```bash
go run main.go path/to/your_song.mxl
```

`cmd/pioke-cli` is the same program:

```bash
go run ./cmd/pioke-cli
```

To open the graphical interface, with song selection:

```bash
go run main.go -ui gui
```

Without `-ui`, running from the source code opens the terminal, and the ready-made packages open the window. Giving a song or `-out` always uses the terminal.

### Language

PioKe starts in English. To use it in Portuguese, change **Language (Idioma)** in the window's **Settings**; the change is immediate, applies to the phones' page too and is saved for the next time. On the command line, `-lang pt` or `-lang en` chooses the language of that run, and the saved language also applies to the terminal.

Error messages from Go itself and from the operating system may still appear in English or in the language of the system.

### Songs

The `songs/` folder has Brazilian and international examples in the public domain, with lyrics, melody and accompaniment, two of them with percussion (credits in [`songs/CREDITOS.md`](songs/CREDITOS.md), in Portuguese). To add others, copy `.mxl`, `.musicxml`, `.xml`, `.kar` or `.mid` files there, or write the song in JSON/YAML ([guide](docs/song_creation_guide.md)).

Where to find MusicXML scores:

* [MuseScore.com](https://musescore.com): the largest collection. The public domain ones are free; many others require a subscription.
* [OpenScore Lieder](https://github.com/OpenScore/Lieder): more than a thousand songs for voice and piano, all CC0.
* [CPDL](https://www.cpdl.org): vocal and choral music.

Scores in the `.mscz` format can be exported to MusicXML with [MuseScore Studio](https://musescore.org), which is free. To work well for karaoke, prefer scores with the lyrics written under the melody. Be wary of automatic collections: some have the wrong melody.

In a `.kar` or `.mid`, the file does not say which track is the sung one. PioKe picks the one that best follows the lyrics and, if none is convincing, plays the song and shows the lyrics, but does not score it. The built-in instruments are a selection: the missing ones play with the most similar one, and `-soundfont` accepts a complete set.

### During the song

* If the lyrics start in the first 3 seconds, the song waits for a 3, 2, 1 countdown, with the lyrics already on screen. Each number has a drumstick beat, also when coming back from a pause.
* **Space** (or `P`): pause. Pressing it again shows a 3-second countdown on screen and the song continues from the same point; pressing it during the countdown cancels the resume. In the graphical window, **Enter** also works, for remote controls. The microphone recording pauses along with it and stays aligned with the song.
* **← →** in the graphical window: key, up to 6 semitones each way. **- +**: speed, in steps of 10%. The song restarts from the beginning with the change.
* **↑ ↓** in the graphical window: volume.
* **F11** in the graphical window: full screen.
* **N** in the graphical window: skips the song, without a score, and starts the next one in the phones' queue.
* **q** in the terminal or **Esc** in the graphical window: ends the song. With "Score my singing" on, it shows the score of what was sung up to that point.

### Requests from phones

With the graphical window open, there is a QR code in the corner of the screen. Anyone on the same Wi-Fi points the camera at it and, without installing anything, searches for songs, joins the queue under their own name and sends emojis, which rise on the screen with the name of who sent them.

* The first request opens the queue screen, with a large code. The next song starts by itself after 15 seconds: **Enter** starts it now, **Space** holds it, **Delete** removes the selected song and **Esc** goes to the list. From the list, **Esc** or a click on the code goes back to the queue.
* The list can be viewed by song or by artist.
* Each phone can have up to 3 songs waiting and can only remove its own from the queue.
* Whoever is singing their own request can start, pause, skip, and change the key and speed from their phone. Each request starts in the original key.
* The audience gives scores from 1 to 10, during the song and on the result. The audience's score is their average, from 0 to 100, and appears next to PioKe's, or by itself with "Score my singing" off. Singers can't vote for themselves.
* The 🎬 button sends a video of up to 4 seconds, without sound, which plays twice on the screen. The phone itself cuts and converts it. **Delete** on the computer removes the video from the screen, and "Audience videos" turns them off.
* The first time, Windows asks whether PioKe may use the network: allow it on **private networks**. If the phone does not open the page, check that it is on the same Wi-Fi: guest networks usually keep devices apart.
* The page only answers devices on the local network and does not use the internet. Anyone on that network can take part; to turn it off, change **Phones** to "No".

### Flags

* `-ui tui|gui`: interface in the terminal or in a graphical window. With `gui`, the song is picked on screen, so do not give a file or use `-out`.
* `-lang en|pt`: language of the interface, for this run (see [Language](#language)).
* `-timbre real|additive|karplus`: chooses the sound. `real` (default) uses recorded instruments; `additive` is a synthesizer and `karplus` a simple plucked string. The last two get the song ready much faster, which helps on weak computers. E.g. `go run main.go -timbre additive song.mxl`.
* `-soundfont file.sf2`: replaces the built-in instruments, which are a reduced version, with another General MIDI SoundFont, such as the [complete FluidR3](https://packages.debian.org/stable/fluid-soundfont-gm).
* To replace the instruments without using the flag, put the SoundFont in the program's folder with the name `instrumentos.sf2`: it is used whenever it exists. A good option: [MuseScore_General.sf2](https://ftp.osuosl.org/pub/musescore/soundfont/MuseScore_General/) (206 MB, MIT license).
* `-out song.mp3`: instead of playing, saves the song to a file, in a few seconds, with the chosen timbre and with or without the guide melody. The extension chooses the format: `.mp3` (256 kbps, with title and artist) to listen to and share, or `.wav` (uncompressed, about 5 times larger) to edit. Without an extension, it comes out as MP3.
* `-record`: records the microphone during the song and shows the score at the end. The recording is saved in `recordings/<song>_<date-time>.wav`, with a `.json` of metadata next to it (song, timbre, key, speed and alignment with the song), and can be rated again with the `score` subcommand (below). If there is no microphone, the song plays normally, only without recording. Only the 10 most recent recordings are kept; the oldest ones are deleted. It does not work together with `-out`.

  > **Singing with loudspeakers?** The microphone also picks up the song, which can get in the way of the score. Use headphones or sing close to the microphone. PioKe warns you when the recording seems to have only the sound of the speakers, with nobody singing, but it cannot separate the speakers from a voice singing along.

  > **Building with CGO:** microphone capture uses [`malgo`](https://github.com/gen2brain/malgo), which depends on CGO: you need a C compiler installed (`gcc`) and `CGO_ENABLED=1` (Go's default when a compiler is available) to build the project. On Windows, a simple way to install one: `winget install -e --id BrechtSanders.WinLibs.POSIX.UCRT` (add the installation's `mingw64\bin` folder to the PATH). On Raspberry Pi/Linux, `gcc` is usually already available or is one `apt install build-essential` away.

* `-transpose -2`: changes the key, in semitones, from -12 to 12. Sound, chords and score follow.
* `-speed 80`: changes the speed, as a percentage of the original, from 50 to 150, without changing the key.
* `-guide-volume 35`: volume of the guide melody, from 1 to 100.
* `-guide=false`: plays only the accompaniment (or the chords, if the song has no accompaniment), without the guide melody.

* `-version`: shows the version. Use it alone.

The flags can come in any position relative to the path of the song.

### Your score

In the graphical window, the options are in the **Settings** menu: **F1** or the button at the top of the list (go up from the first song to reach it) and, during the song, **M**. Use ↑ ↓ to choose and ← → to change, or the mouse. The song goes on with the menu open and only restarts, on closing it, if the change requires it.

"Voice effect" makes the microphone come out of the speakers, with **Reverb**, **Chorus**, **In tune** (pulls the voice to the right note) or **Autotune** (the same, with a robotic sound); during the song, **V** switches between them. The score is still given to the original voice. To make it work well:

* Turn off Windows' "Listen to this device", if it is on, or the voice comes out twice.
* TVs often delay the sound. If the voice comes back late, choose the computer's speakers in "Voice output" or use the TV's game mode.
* If it squeals, turn down the "Voice volume" or move the microphone away from the speakers.

Key and speed apply to every song until you change them again. The flags only set the initial values.

The language, timbre, guide, score, level and volume are saved for the next time, in `pioke.json`. A flag given on the command line outweighs the saved value. The list shows your record in each song, at the chosen level; interrupted songs and those slower than the original do not count.

With "Score my singing" on, the screen shows the notes of the melody going by and your voice over them: green when it is in tune, orange when it is not. The tolerance depends on the level. "On-screen melody" switches the drawing between bars and waves.

The **Songs** option switches between all of them and only those with lyrics, and is also saved.

**View by** (or Tab) switches between the list by song and the one grouped by artist.

With the mouse, scroll the list with the wheel, with the scroll bar or by holding its ↑ ↓ buttons, which speed up and stop at the last song. Holding the arrow key does the same. During the song, the commands in the footer can be clicked and the wheel changes the volume.

To find a song, type part of the title or of the artist; accents make no difference and Esc clears the search.

To save a song as MP3, use the **Export MP3** button on its row (→ and Enter, or a click). The file goes to the `exports/` folder, with the key, speed, timbre and guide melody that are chosen: with the guide off, only the accompaniment comes out.

With "Score my singing" on (or `-record`), the score appears when the song ends: in the graphical window, a screen with the score and the best and worst parts; in the terminal, the full report. If you stop halfway, the score only covers what had already played, and the screen says up to where. Stopping before the first sung note goes straight back to the list. Songs without lyrics are recorded, but not scored.

* `-level easy|medium|hard`: difficulty level of the score (default `medium`).

```bash
go run main.go -ui gui -record -level easy
```

### The `score` subcommand

Rates a recording made with `-record` against the reference melody of the original song: pitch (with YIN pitch detection), rhythm and coverage, plus the note-by-note details.

```bash
go run ./cmd/pioke-cli score recordings/my-song_20260812-140750.wav -level medium
```

* `<recording.wav>` (positional, required): path of the `.wav` saved by `-record`. The corresponding metadata `.json` (same base name) must be next to it.
* **More forgiving start:** in the first 3 seconds of singing, counted from the first note of the melody, pitch and rhythm mistakes take off 20% fewer points, at every level. Notes that were not sung earn no points. In the details, those notes appear with `*`.
* `-level easy|medium|hard`: difficulty level (default `medium`). It controls the pitch and rhythm tolerance and how generous the score is. On easy, singing badly stays close to 50, singing reasonably well reaches 90, and only singing really well goes over 95. On medium, those who sing reasonably well stay close to 80, and on hard, 65. Singing in another octave, using a low-volume microphone or having a sound delay does not take off points. The full table is in `pkg/scoring/preset.go`.
* `-song path`: overrides the reference song; by default it uses the song in the recording's metadata.
* `-lang en|pt`: language of the report.

---

## 🌍 Translations

The code and the documentation are written in English. Each English text of the interface is also the key of its translation: the Portuguese ones are in [`pkg/i18n/pt.go`](pkg/i18n/pt.go) and, for the phones' page, in [`pkg/party/web/pt.js`](pkg/party/web/pt.js). When you add or change a text, update these files: the tests point out texts without a translation and translations no longer used.

---

## 📜 License

This project is under the **GNU Affero General Public License v3.0 (AGPL-3.0)**. See the `LICENSE` file for details.

The built-in instruments are a selection from the **Fluid R3 GM** SoundFont, by Frank Wen, under the MIT license (see [`pkg/soundfont/LICENSE-FluidR3.txt`](pkg/soundfont/LICENSE-FluidR3.txt)), played with the [go-meltysynth](https://github.com/sinshu/go-meltysynth) library (MIT). MP3 export uses [shine-mp3](https://github.com/braheezy/shine-mp3) (LGPL).
