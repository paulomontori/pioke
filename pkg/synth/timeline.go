package synth

import (
	"cmp"
	"math"
	"slices"

	"pioke/pkg/model"
)

// RenderSong sintetiza a timeline completa de uma música em um único buffer PCM estéreo 16-bit,
// combinando a melodia (Melody) e o acompanhamento (Tracks). Cada linha é sintetizada
// separadamente, para manter a fase contínua entre notas vizinhas da mesma linha, e depois somada.
func RenderSong(s *model.Karaoke) []byte { return renderSong(s, addSequence, 1) }

func renderSong(s *model.Karaoke, render sequenceRenderer, guideGain float64) []byte {
	return mix(render, BuildSegments(s), guideGain, buildAccompanimentTracks(s), accompanimentGain, 0)
}

// RenderBackingWithTimbre sintetiza a música sem a melodia guia, para quem canta com caixa de som e
// grava: o microfone captaria o guia e ele contaria como canto. Toca as vozes de acompanhamento ou,
// se a música não tiver nenhuma, os acordes. O áudio tem sempre a duração da música.
func RenderBackingWithTimbre(s *model.Karaoke, timbre Timbre) []byte {
	return StreamSong(s, timbre, 0).Bytes()
}

// renderLight gera a música com um dos timbres que não usam amostras.
func renderLight(s *model.Karaoke, timbre Timbre, guideGain float64) []byte {
	render := sequenceRenderer(addSequence)
	if timbre == TimbreKarplus {
		render = addSequenceKS
	}
	if guideGain > 0 {
		return renderSong(s, render, guideGain)
	}
	accompaniment := buildAccompanimentTracks(s)
	if len(accompaniment) == 0 {
		accompaniment = [][]Segment{chordSegments(s.Chords)}
	}
	return mix(render, nil, 0, accompaniment, backingGain, s.DurationMS)
}

// line monta uma linha de segmentos a partir de sons em ordem de início, com silêncio nos intervalos.
type line struct {
	segs  []Segment
	endMS int64
}

// add acrescenta um som. Se ele começa antes de o anterior acabar, toca só o que sobra, para não atrasar
// os seguintes.
func (l *line) add(start, end int64, freqs []float64) {
	if start > l.endMS {
		l.segs = append(l.segs, Segment{DurationMS: start - l.endMS})
		l.endMS = start
	}
	if end > l.endMS {
		l.segs = append(l.segs, Segment{Freqs: freqs, DurationMS: end - l.endMS})
		l.endMS = end
	}
}

// chordSegments produz uma linha só com os acordes.
func chordSegments(chords []model.Chord) []Segment {
	var l line
	for _, c := range chords {
		l.add(c.StartMS, c.StartMS+c.DurationMS, GetChordFrequencies(c.Name))
	}
	return l.segs
}

// BuildSegments converte a melodia guia em uma linha de segmentos. Os acordes que tocam junto com a guia
// (ver model.Chord.Sounds) entram na mesma linha, nos trechos em que não há melodia.
func BuildSegments(s *model.Karaoke) []Segment {
	var l line
	chords := s.Chords
	chordsUntil := func(ms int64) {
		for len(chords) > 0 && chords[0].StartMS < ms {
			if c := chords[0]; c.Sounds {
				l.add(c.StartMS, min(c.StartMS+c.DurationMS, ms), GetChordFrequencies(c.Name))
			}
			chords = chords[1:]
		}
	}
	for _, n := range s.Melody {
		chordsUntil(n.StartMS)
		l.add(n.StartMS, n.EndMS(), []float64{NoteToFrequency(n.Key)})
	}
	chordsUntil(math.MaxInt64)
	return l.segs
}

// buildAccompanimentTracks converte o acompanhamento, menos a percussão, em linhas de segmentos.
//
// Uma linha só comporta uma nota por vez, e várias notas podem soar juntas. Por isso cada nota vai para a
// primeira linha que já estiver livre no instante em que ela começa, abrindo outra quando todas estão
// ocupadas.
func buildAccompanimentTracks(s *model.Karaoke) [][]Segment {
	var notes []model.Note
	for _, t := range s.Tracks {
		if !t.Drums {
			notes = append(notes, t.Notes...)
		}
	}
	slices.SortStableFunc(notes, func(a, b model.Note) int {
		return cmp.Or(cmp.Compare(a.StartMS, b.StartMS), cmp.Compare(b.Key, a.Key))
	})

	var lines []*line
	for _, n := range notes {
		var free *line
		for _, l := range lines {
			if l.endMS <= n.StartMS {
				free = l
				break
			}
		}
		if free == nil {
			free = &line{}
			lines = append(lines, free)
		}
		free.add(n.StartMS, n.EndMS(), []float64{NoteToFrequency(n.Key)})
	}

	out := make([][]Segment, len(lines))
	for i, l := range lines {
		out[i] = l.segs
	}
	return out
}
