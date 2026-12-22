package synth

import "strings"

// Como se costuma escrever cada tom: Mi bemol maior, e não Ré sustenido maior.
var (
	majorKeyNames = [12]string{"C", "Db", "D", "Eb", "E", "F", "F#", "G", "Ab", "A", "Bb", "B"}
	minorKeyNames = [12]string{"C", "C#", "D", "Eb", "E", "F", "F#", "G", "G#", "A", "Bb", "B"}

	flatNames = [12]string{"C", "Db", "D", "Eb", "E", "F", "Gb", "G", "Ab", "A", "Bb", "B"}
	// Sem saber o tom, a grafia mais comum de cada nota.
	usualNames = [12]string{"C", "C#", "D", "Eb", "E", "F", "F#", "G", "Ab", "A", "Bb", "B"}
)

func pitchClass(midi int) int { return ((midi % 12) + 12) % 12 }

// TransposeNote desloca uma nota com oitava (ex: "G4") em semitons. O que não for uma nota volta como
// veio.
func TransposeNote(note string, semitones int) string {
	freq, ok := NoteNameToFrequency(note)
	if !ok || semitones == 0 {
		return note
	}
	return NoteName(FrequencyToNote(freq) + semitones)
}

// TransposeKey desloca um tom (ex: "C", "F#m") em semitons.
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

// TransposeChord desloca uma cifra (ex: "Am7", "D7/F#") em semitons. key é o tom de destino, que decide
// entre sustenidos e bemóis; pode ser vazio.
func TransposeChord(chord string, semitones int, key string) string {
	root, quality, ok := splitNoteName(strings.TrimSpace(chord))
	if !ok || semitones == 0 {
		return chord
	}
	names := namesInKey(key)
	if i := strings.LastIndexByte(quality, '/'); i >= 0 {
		// Em "C6/9" o que vem depois da barra não é uma nota, e fica como está.
		if bass, rest, ok := splitNoteName(quality[i+1:]); ok && rest == "" {
			quality = quality[:i+1] + names[pitchClass(bass+semitones)]
		}
	}
	return names[pitchClass(root+semitones)] + quality
}

// namesInKey escolhe a grafia das notas em um tom.
func namesInKey(key string) [12]string {
	root, quality, ok := splitNoteName(strings.TrimSpace(key))
	if !ok {
		return usualNames
	}
	flatKeys := "F Bb Eb Ab Db Gb"
	if isMinorQuality(strings.TrimSpace(quality)) {
		root += 3 // a armadura é a do relativo maior
	}
	name := flatNames[pitchClass(root)]
	if strings.HasPrefix(strings.TrimSpace(key), "F#") || strings.HasPrefix(strings.TrimSpace(key), "D#") {
		name = "F#" // seis acidentes: vale a grafia do próprio tom
	}
	for k := range strings.FieldsSeq(flatKeys) {
		if k == name {
			return flatNames
		}
	}
	return [12]string(noteNames)
}
