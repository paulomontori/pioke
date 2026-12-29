# Changelog

What changed in each version of PioKe. The full history is in the [commits](https://github.com/paulomontori/pioke/commits/main).

## v0.1.0-beta.5 (2026-12-29)

PioKe in English and Portuguese, and more natural voice effects.

- The window, the terminal, the phones' page and the messages are available in English and Portuguese. Choose in Settings, under "Language (Idioma)", or with the `-lang en|pt` flag. It starts in English until you choose.
- The code and the documentation are now in English. In the packages, `LEIA-ME.txt` became `README.txt` and the `licencas` folder became `licenses`.
- Skip the song and go straight to the next one in the queue: the N key on the computer, or the Skip button on the phone of whoever is singing.
- The list by artist, on the phones' page too.
- More natural voice effects: pitch correction neither clicks nor makes the voice nasal, Reverb and Chorus are softer, and a loud voice no longer sounds harsh.
- With the real instruments, the songs have a more even volume: a single loud hit no longer makes the whole song quiet.

## v0.1.0-beta.4 (2026-12-24)

The voice gets effects, and the audience gives scores.

- Voice effects: the microphone comes out of the speakers with Reverb, Chorus, subtle pitch correction or Autotune, with its own volume and sound output. The score still goes by the original voice.
- Audience's score, given from the phones, next to PioKe's score.
- Videos of up to 4 seconds sent from the phones.
- Whoever sings a request made from a phone can start, pause and change the key and speed from it.
- The options moved from the top of the list to a menu, which also opens during the song.
- The on-screen melody can appear as waves.
- The difficulty levels are more different from each other: medium is more demanding, and the color of the voice on screen follows the level. Old records on medium may be harder to beat.

## v0.1.0-beta.3 (2026-12-24)

The audience takes part from their phones.

- Requests from phones: a QR code in the corner of the screen opens a page, on the local network, to search for songs, join the queue and send emojis to the screen. The next in the queue starts by itself. It can be turned off in "Phones".

## v0.1.0-beta.2 (2026-12-24)

MIDI karaoke and songs that start playing almost at once.

- Reads MIDI karaoke (`.kar` and `.mid`): lyrics with the file's line breaks, every track, and volume, pan, pedal and pitch bend in the `real` timbre. The melody that is scored is found automatically.
- Duets in `.kar`, with one singer in each track, are scored on both voices.
- `.kar` and `.mid` files with damaged pieces play with what can be saved.
- The title and artist of a `.kar` combine the file's marks with its name, in the "Artist - Title" pattern.
- The list opens much faster in folders with thousands of songs.
- The song starts playing almost at once: the rest of the sound is generated while it plays.
- In the terminal, the lyrics appear in lines, not by measure.
- The chords change at the right moment within the measure.
- A tied note interrupted halfway no longer counts as half in the partial score.
- A song with lyrics but no known melody warns that it is not scored before recording.

## v0.1.0-beta.1 (2026-12-22)

First version with ready-made packages, for testing.

### Songs

- Reads JSON, YAML and MusicXML (`.musicxml`, `.xml` and `.mxl`).
- Scores played in full: every part, repeats, endings, D.C., D.S., Coda and Fine, with dynamics, ornaments, instruments and percussion.
- 19 example scores in the public domain, two of them with percussion.

### Sound

- Three timbres: recorded instruments (default), additive synthesizer and Karplus-Strong string. Accepts another SoundFont with `-soundfont`.
- Guide melody with adjustable volume, or off.
- Key from -12 to 12 semitones and speed from 50 to 150%.
- Export to MP3 and WAV, without having to play the song.
- Lyrics synchronized by the actual position of the audio.

### Score

- Microphone recording and rating of pitch, rhythm and coverage, at three levels.
- A more generous score, with no penalty for octave, a quiet microphone or sound delay.
- Partial score when the song is interrupted.
- A warning when the recording seems to have only the sound of the speakers.
- `score` subcommand to rate recordings again.

### Interface

- Terminal and graphical window, with pause and a countdown before singing.
- In the window: search, view by artist, filter for songs with lyrics, mouse use, live pitch, records and saved preferences.

### Packages

- Windows (x64), Linux (x64) and Raspberry Pi (64-bit), built and checked automatically.
