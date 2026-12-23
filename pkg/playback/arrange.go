package playback

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"pioke/pkg/model"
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
func (o Options) Arrange(s *model.Karaoke) *model.Karaoke {
	if o.Transpose == 0 && o.speed() == 100 {
		return s
	}
	scale := func(ms int64) int64 { return int64(math.Round(float64(ms) * 100 / float64(o.speed()))) }
	// Converte início e fim, e não a duração, para o arredondamento não abrir vãos entre notas.
	span := func(start, dur *int64) {
		end := scale(*start + *dur)
		*start = scale(*start)
		*dur = max(end-*start, 1)
	}
	out := *s
	out.Key = synth.TransposeKey(s.Key, o.Transpose)
	out.DurationMS = scale(s.DurationMS)
	cover := func(start, dur int64) { out.DurationMS = max(out.DurationMS, start+dur) }

	out.Tempos = slices.Clone(s.Tempos)
	for i := range out.Tempos {
		t := &out.Tempos[i]
		t.StartMS, t.BPM = scale(t.StartMS), t.BPM*float64(o.speed())/100
	}
	out.Lyrics = slices.Clone(s.Lyrics)
	for i := range out.Lyrics {
		l := &out.Lyrics[i]
		span(&l.StartMS, &l.DurationMS)
		cover(l.StartMS, l.DurationMS)
	}
	out.Sections = slices.Clone(s.Sections)
	for i := range out.Sections {
		sec := &out.Sections[i]
		span(&sec.StartMS, &sec.DurationMS)
		cover(sec.StartMS, sec.DurationMS)
	}
	out.Chords = slices.Clone(s.Chords)
	for i := range out.Chords {
		c := &out.Chords[i]
		span(&c.StartMS, &c.DurationMS)
		cover(c.StartMS, c.DurationMS)
		c.Name = synth.TransposeChord(c.Name, o.Transpose, out.Key)
	}

	notes := func(list []model.Note, semitones int) []model.Note {
		arranged := make([]model.Note, 0, len(list))
		for _, n := range list {
			n.Key += semitones
			if n.Key < 0 || n.Key > 127 {
				continue // fora do que existe em MIDI
			}
			span(&n.StartMS, &n.DurationMS)
			cover(n.StartMS, n.DurationMS)
			arranged = append(arranged, n)
		}
		return arranged
	}
	out.Melody = notes(s.Melody, o.Transpose)
	for i := 1; i < len(out.Melody); i++ {
		// Notas de menos de 1 ms depois de acelerar: a melodia continua sem sobreposição.
		previous := out.Melody[i-1]
		out.Melody[i].StartMS = max(out.Melody[i].StartMS, previous.EndMS())
		cover(out.Melody[i].StartMS, out.Melody[i].DurationMS)
	}
	out.Tracks = slices.Clone(s.Tracks)
	for i := range out.Tracks {
		t := &out.Tracks[i]
		semitones := o.Transpose
		if t.Drums {
			semitones = 0 // cada tecla é uma peça, não uma altura
		}
		t.Notes = notes(t.Notes, semitones)
		t.Controls = slices.Clone(t.Controls)
		for j := range t.Controls {
			t.Controls[j].StartMS = scale(t.Controls[j].StartMS)
		}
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
