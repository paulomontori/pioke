package synth

import "strings"

// How each key is usually written: E flat major, not D sharp major.
var (
	majorKeyNames = [12]string{"C", "Db", "D", "Eb", "E", "F", "F#", "G", "Ab", "A", "Bb", "B"}
	minorKeyNames = [12]string{"C", "C#", "D", "Eb", "E", "F", "F#", "G", "G#", "A", "Bb", "B"}

	flatNames = [12]string{"C", "Db", "D", "Eb", "E", "F", "Gb", "G", "Ab", "A", "Bb", "B"}
	// Without knowing the key, the most common spelling of each note.
	usualNames = [12]string{"C", "C#", "D", "Eb", "E", "F", "F#", "G", "Ab", "A", "Bb", "B"}
)

func pitchClass(midi int) int { return ((midi % 12) + 12) % 12 }

// TransposeNote moves a note with its octave (e.g. "G4") by semitones. What is not a note comes
// back as it was.
func TransposeNote(note string, semitones int) string {
	freq, ok := NoteNameToFrequency(note)
	if !ok || semitones == 0 {
		return note
	}
	return NoteName(FrequencyToNote(freq) + semitones)
}

// TransposeKey moves a key (e.g. "C", "F#m") by semitones.
func TransposeKey(key string, semitones int) string {
	root, quality, ok := splitNoteName(strings.TrimSpace(key))
	if !ok || semitones == 0 {
		return key
	}
	names := majorKeyNames
	if isMinorQuality(strings.TrimSpace(quality)) {
		names = minorKeyNames
	}
	return names[pitchClass(root+semitones)] + quality
}

// TransposeChord moves a chord (e.g. "Am7", "D7/F#") by semitones. key is the target key, which
// decides between sharps and flats; it may be empty.
func TransposeChord(chord string, semitones int, key string) string {
	root, quality, ok := splitNoteName(strings.TrimSpace(chord))
	if !ok || semitones == 0 {
		return chord
	}
	names := namesInKey(key)
	if i := strings.LastIndexByte(quality, '/'); i >= 0 {
		// In "C6/9" what comes after the slash is not a note, and stays as it is.
		if bass, rest, ok := splitNoteName(quality[i+1:]); ok && rest == "" {
			quality = quality[:i+1] + names[pitchClass(bass+semitones)]
		}
	}
	return names[pitchClass(root+semitones)] + quality
}

// namesInKey picks the spelling of the notes in a key.
func namesInKey(key string) [12]string {
	root, quality, ok := splitNoteName(strings.TrimSpace(key))
	if !ok {
		return usualNames
	}
	flatKeys := "F Bb Eb Ab Db Gb"
	if isMinorQuality(strings.TrimSpace(quality)) {
		root += 3 // the key signature is that of the relative major
	}
	name := flatNames[pitchClass(root)]
	if strings.HasPrefix(strings.TrimSpace(key), "F#") || strings.HasPrefix(strings.TrimSpace(key), "D#") {
		name = "F#" // six accidentals: the spelling of the key itself is used
	}
	for k := range strings.FieldsSeq(flatKeys) {
		if k == name {
			return flatNames
		}
	}
	return [12]string(noteNames)
}
