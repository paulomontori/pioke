# Song Creation Guide for PioKe

This guide explains how to create song files compatible with **PioKe** in the **JSON** or **YAML** formats. Save the files in the `songs/` folder.

If you already have the song in MusicXML (`.musicxml`, `.xml` or `.mxl`) or in MIDI karaoke (`.kar` or `.mid`), you do not need this guide: just copy it to the same folder.

---

## 📄 Supported Formats

This guide applies to `.json`, `.yaml` and `.yml` files. You can organize the structure in a **flat** way (fields at the root) or a **wrapped** one (with the `metadata` key).

---

## 🎼 Basic Structure

A song file has two main parts:
1. **Header/Metadata**: information about title, artist, key and BPM.
2. **Timeline (`timeline`)**: a list of time-synchronized events with lyrics, chords and advanced singing properties.

---

## 🛠️ Metadata Fields

| Field | Type | Required | Description |
| :--- | :--- | :--- | :--- |
| `title` | `string` | **Yes** | Name of the song |
| `artist` | `string` | No | Name of the artist/band |
| `bpm` | `int` | No | Beats per minute. Only used to compute missing durations; it does not change the times given |
| `key` | `string` | No | Main key of the song (e.g. `"C"`, `"Am"`, `"E"`) |
| `time_signature` | `string` | No | Time signature (e.g. `"4/4"`, `"3/4"`) |

---

## ⏱️ Timeline Fields (`timeline`)

Each item of the `timeline` list is an event at a given moment of the song:

| Field | Type | Description |
| :--- | :--- | :--- |
| `time_ms` | `int64` | Start of the event, in milliseconds from the beginning of the song (e.g. `15000`). |
| `timestamp` | `string` | Alternative to `time_ms`, as text (e.g. `"00:15.00"`). Only used if `time_ms` is missing or 0. |
| `duration_ms` | `int64` | Duration of the event in milliseconds. |
| `lyric` | `string` | Part of the lyrics. A text starting with `[`, such as `"[INTRO]"`, is a marker and does not count as lyrics. |
| `chord` | `string` | Chord symbol (e.g. `"C"`, `"Am"`, `"G7"`, `"D7/F#"`). |
| `syllables` | `array` | Syllables with time and note. This is the melody of the song. |
| `accompaniment` | `array` | Notes that sound along with the melody, without lyrics. Uses the same fields as `syllables`. |
| `velocity` | `int` | Intensity (0-127). It is read, but does not change the sound yet. |
| `articulation` | `string` | Articulation (e.g. `"legato"`, `"staccato"`). It is read, but does not change the sound yet. |

### Syllable Structure (`syllables`)

For finer karaoke control and pitch scoring, you can detail the syllables inside a timeline event:

| Field | Type | Description |
| :--- | :--- | :--- |
| `text` | `string` | The text of the syllable. In the last syllable of each word, include the space at the end (e.g. `"Mar"`, `"cha "`). |
| `offset_ms` | `int64` | Start time of the syllable relative to the `time_ms` of the parent event. |
| `duration_ms` | `int64` | Duration of the syllable in milliseconds. |
| `pitch` | `string` | Melody note, with its octave (e.g. `"G4"`, `"C#5"`). Middle C is `"C4"`. |
| `tied` | `bool` | `true` if the syllable prolongs the previous note, without a new attack. |

In `accompaniment`, three more fields apply to the `real` timbre:

| Field | Type | Description |
| :--- | :--- | :--- |
| `program` | `int` | General MIDI instrument, from 1 to 128 (e.g. `25` = nylon guitar). Without it, piano. |
| `velocity` | `int` | Intensity of the note, from 1 to 127. |
| `drum` | `int` | General MIDI percussion piece (e.g. `38` = snare drum), instead of `pitch`. |

### What plays and what is scored

* **Only `chord` and `lyric`:** plays the chords and shows the lyrics, but the singing can't be scored.
* **`syllables` with `pitch`:** plays the guide melody, and the song is scored. In that event, the chord appears on screen, but does not sound along with the melody.
* **With the guide melody off:** plays the `accompaniment` or, if the song has none, the chords.

---

## 💡 Complete Examples

Both use the beginning of "Marcha Soldado", a traditional song in the public domain.

### 1. YAML example (simple)

```yaml
title: "Marcha Soldado"
artist: "Tradicional brasileira"
bpm: 120
key: "C"
time_signature: "2/4"
timeline:
  - time_ms: 0
    duration_ms: 3000
    chord: "C"
    lyric: "Marcha, soldado, cabeça de pa"
  - time_ms: 3000
    duration_ms: 1000
    chord: "G7"
    lyric: "pel"
```

### 2. JSON example (with syllables, is scored)

```json
{
  "metadata": {
    "title": "Marcha Soldado",
    "artist": "Tradicional brasileira",
    "bpm": 120,
    "key": "C",
    "time_signature": "2/4"
  },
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
    },
    {
      "time_ms": 1000,
      "duration_ms": 1000,
      "chord": "C",
      "lyric": "dado, ca",
      "syllables": [
        { "text": "da", "offset_ms": 0, "duration_ms": 500, "pitch": "C4" },
        { "text": "do, ", "offset_ms": 500, "duration_ms": 250, "pitch": "C4" },
        { "text": "ca", "offset_ms": 750, "duration_ms": 250, "pitch": "E4" }
      ]
    }
  ]
}
```

---

## 🔍 Important Rules

1. **Title validation**: the `title` field is required. If a file is created without a title, PioKe's library automatically ignores it when scanning the folder.
2. **Chord names**: use common chord symbols, including extensions and bass (e.g. `C#`, `Dm7`, `C7M`, `E5+`, `D7/F#`). If the root is recognized and the rest is not, the plain chord plays, major or minor.
3. **Time order**: make sure the `time_ms` values are in ascending order in the `timeline` list.
4. **Events without syllables**: if the `syllables` field is not given, PioKe shows the `lyric` field during the whole event and plays the chord in `chord`.
5. **Missing times**: events without `time_ms` or `timestamp`, or with `time_ms: 0` after the first one, start at the end of the previous event; without `duration_ms`, the duration is inferred from the next event, from the previous one or from one measure at the song's BPM. An invalid `timestamp` prevents the song from loading.
