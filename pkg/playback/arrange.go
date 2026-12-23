package playback

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"pioke/pkg/songfile"
	"pioke/pkg/synth"
)

// Limites de Options.Transpose e Options.Speed.
const (
	MaxTranspose = 12
	MinSpeed     = 50
	MaxSpeed     = 150
)

// speed retorna Options.Speed, com o zero valendo 100%.
func (o Options) speed() int {
	if o.Speed == 0 {
		return 100
	}
	return o.Speed
}

// Arrange retorna a música no tom e na velocidade escolhidos, sem alterar s. Som, letra, cifras e nota
// saem todos dela, então quem carrega uma música deve chamar Arrange uma vez e usar só o resultado.
func (o Options) Arrange(s *songfile.Song) *songfile.Song {
	if o.Transpose == 0 && o.speed() == 100 {
		return s
	}
	scale := func(ms int64) int64 { return int64(math.Round(float64(ms) * 100 / float64(o.speed()))) }
	out := *s
	out.Key = synth.TransposeKey(s.Key, o.Transpose)
	out.BPM = int(math.Round(float64(s.BPM) * float64(o.speed()) / 100))
	out.Metadata.Key, out.Metadata.BPM = out.Key, out.BPM

	out.Timeline = slices.Clone(s.Timeline)
	for i := range out.Timeline {
		ev := &out.Timeline[i]
		start := ev.TimeMS
		// Converte início e fim, e não a duração, para o arredondamento não abrir vãos entre notas.
		ev.TimeMS = scale(start)
		ev.DurationMS = scale(start+ev.DurationMS) - ev.TimeMS
		ev.Duration = time.Duration(ev.TimeMS) * time.Millisecond
		ev.Timestamp = "" // só serve para ler a música, e não valeria mais

		ev.ChordStr = synth.TransposeChord(ev.ChordStr, o.Transpose, out.Key)
		if ev.Chord != nil {
			chord := *ev.Chord
			chord.Name = synth.TransposeChord(chord.Name, o.Transpose, out.Key)
			ev.Chord = &chord
		}
		notes := func(list []songfile.Syllable) []songfile.Syllable {
			list = slices.Clone(list)
			for j := range list {
				n := &list[j]
				from := start + n.OffsetMS
				n.OffsetMS = scale(from) - ev.TimeMS
				n.DurationMS = scale(from+n.DurationMS) - scale(from)
				n.Pitch = synth.TransposeNote(n.Pitch, o.Transpose)
			}
			return list
		}
		ev.Syllables = notes(ev.Syllables)
		ev.Accompaniment = notes(ev.Accompaniment)
	}
	return &out
}

// ArrangementLabel descreve o tom e a velocidade (ex: "tom +2, 80%"), ou é vazio nos originais.
func (o Options) ArrangementLabel() string {
	var parts []string
	if o.Transpose != 0 {
		parts = append(parts, fmt.Sprintf("tom %+d", o.Transpose))
	}
	if o.speed() != 100 {
		parts = append(parts, fmt.Sprintf("%d%%", o.speed()))
	}
	return strings.Join(parts, ", ")
}
