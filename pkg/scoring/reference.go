// Package scoring avalia a qualidade de uma gravação de voz (microfone) contra a melodia de
// referência de uma música do PioKe — pontuação de afinação, ritmo e cobertura. Não depende do
// pacote playback nem altera o pipeline de reprodução do guia vocal; consome apenas model.Karaoke
// (já carregado por pkg/parser/pkg/song) e o PCM gravado.
package scoring

import (
	"pioke/pkg/model"
	"pioke/pkg/synth"
)

// ReferenceNote é uma nota da melodia vocal de referência, com tempo absoluto (relativo ao início
// da música, não ao evento da timeline que a contém).
type ReferenceNote struct {
	StartMS    int64
	DurationMS int64
	Pitch      string // nome da nota, ex: "C4"
	FreqHz     float64
	Lyric      string // sílaba cantada nesta nota, útil pra UI mostrar qual trecho é este
}

func (n ReferenceNote) EndMS() int64 { return n.StartMS + n.DurationMS }

// ExtractReferenceNotes retorna as notas da melodia, as mesmas que tocam como guia, com a sílaba de cada
// uma.
func ExtractReferenceNotes(s *model.Karaoke) []ReferenceNote {
	notes := make([]ReferenceNote, len(s.Melody))
	for i, n := range s.Melody {
		notes[i] = ReferenceNote{StartMS: n.StartMS, DurationMS: n.DurationMS, Pitch: synth.NoteName(n.Key), FreqHz: synth.NoteToFrequency(n.Key)}
		if n.Syllable >= 0 {
			notes[i].Lyric = s.Lyrics[n.Syllable].Text
		}
	}
	return notes
}
