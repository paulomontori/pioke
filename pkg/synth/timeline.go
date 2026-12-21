package synth

import (
	"cmp"
	"slices"

	"pioke/pkg/model"
)

// RenderSong sintetiza a timeline completa de uma música em um único buffer PCM estéreo 16-bit,
// combinando a melodia (Syllables) e o acompanhamento de outras vozes (Accompaniment, ex: baixo
// de violão) quando presente.
//
// As linhas são renderizadas SEPARADAMENTE (cada uma com RenderSequence, que preserva fase
// contínua entre notas adjacentes da mesma linha) e depois somadas amostra a amostra com mixTracks —
// em vez de achatar todas em uma lista única de segmentos com contagem de vozes variável, o que
// forçava reiniciar a fase de tudo (inclusive notas já soando) toda vez que o acompanhamento
// entrava ou saía, produzindo estalos audíveis a cada uma dessas trocas.
func RenderSong(s *model.Song) []byte {
	return renderTracks(s, RenderSequence)
}

// renderTracks sintetiza a melodia e cada linha do acompanhamento com render, e soma tudo.
func renderTracks(s *model.Song, render func([]Segment) []byte) []byte {
	tracks := [][]byte{render(BuildSegments(s))}
	for _, segs := range buildAccompanimentTracks(s) {
		tracks = append(tracks, render(segs))
	}
	return mixTracks(tracks)
}

// RenderBackingWithTimbre sintetiza a música sem a melodia guia, para quem canta com caixa de som e
// grava: o microfone captaria o guia e ele contaria como canto. Toca as vozes de acompanhamento ou,
// se a música não tiver nenhuma, os acordes. O áudio tem sempre a duração da música.
func RenderBackingWithTimbre(s *model.Song, timbre Timbre) []byte {
	render := RenderSequence
	if timbre == TimbreKarplus {
		render = RenderSequenceKS
	}

	tracks := [][]byte{render([]Segment{{DurationMS: s.TotalDurationMS()}})}
	accompaniment := buildAccompanimentTracks(s)
	if len(accompaniment) == 0 {
		accompaniment = [][]Segment{buildChordSegments(s)}
	}
	for _, segs := range accompaniment {
		tracks = append(tracks, render(segs))
	}
	return mixTracks(tracks)
}

// buildChordSegments produz uma linha só com o acorde de cada evento.
func buildChordSegments(s *model.Song) []Segment {
	var segs []Segment
	var cursorMS int64
	for i := range s.Timeline {
		event := &s.Timeline[i]
		if gap := event.TimeMS - cursorMS; gap > 0 {
			segs = append(segs, Segment{DurationMS: gap})
			cursorMS = event.TimeMS
		}
		dur := event.TimeMS + event.DurationMS - cursorMS
		if dur <= 0 {
			continue
		}
		segs = append(segs, Segment{Freqs: GetChordFrequencies(chordOf(event)), DurationMS: dur})
		cursorMS += dur
	}
	return segs
}

// BuildSegments converte a melodia da timeline (Syllables, com fallback para a cifra do evento
// quando a sílaba não tem pitch) em uma sequência plana de segmentos de áudio, preenchendo
// silêncio nos intervalos entre eventos e entre sílabas. É determinística — não depende de
// temporização de reprodução em tempo real.
func BuildSegments(s *model.Song) []Segment {
	var segs []Segment
	var cursorMS int64

	appendSilence := func(durMS int64) {
		if durMS > 0 {
			segs = append(segs, Segment{DurationMS: durMS})
		}
	}

	for i := range s.Timeline {
		event := &s.Timeline[i]

		if event.TimeMS > cursorMS {
			appendSilence(event.TimeMS - cursorMS)
			cursorMS = event.TimeMS
		}

		if len(event.Syllables) > 0 {
			for _, syl := range event.Syllables {
				sylStart := event.TimeMS + syl.OffsetMS
				if sylStart > cursorMS {
					appendSilence(sylStart - cursorMS)
					cursorMS = sylStart
				}
				dur := syl.DurationMS
				if dur <= 0 {
					continue
				}

				var freqs []float64
				if syl.Pitch != "" {
					if freq, ok := NoteNameToFrequency(syl.Pitch); ok {
						freqs = []float64{freq}
					}
				}
				if len(freqs) == 0 {
					freqs = GetChordFrequencies(chordOf(event))
				}

				// Nota ligada à anterior: prolonga o mesmo segmento, sem novo ataque.
				if n := len(segs); syl.Tied && n > 0 && slices.Equal(segs[n-1].Freqs, freqs) {
					segs[n-1].DurationMS += dur
				} else {
					segs = append(segs, Segment{Freqs: freqs, DurationMS: dur})
				}
				cursorMS += dur
			}
			continue
		}

		dur := event.DurationMS
		if dur <= 0 {
			dur = 800
		}
		segs = append(segs, Segment{Freqs: GetChordFrequencies(chordOf(event)), DurationMS: dur})
		cursorMS += dur
	}

	return segs
}

// accompanimentNote é uma nota de acompanhamento com tempo absoluto na música.
type accompanimentNote struct {
	startMS, endMS int64
	freq           float64
	tied           bool
}

// buildAccompanimentTracks converte TimelineEvent.Accompaniment (outras vozes simultâneas à
// melodia, ex: baixo de violão) em linhas de segmentos, sem fallback de cifra e sem letra.
//
// Uma linha só comporta uma nota por vez, e a partitura pode ter várias vozes de acompanhamento
// soando juntas. Por isso cada nota vai para a primeira linha que já estiver livre no instante em
// que ela começa, abrindo outra quando todas estão ocupadas.
func buildAccompanimentTracks(s *model.Song) [][]Segment {
	var notes []accompanimentNote
	for i := range s.Timeline {
		event := &s.Timeline[i]
		for _, acc := range event.Accompaniment {
			freq, ok := NoteNameToFrequency(acc.Pitch)
			if !ok || acc.DurationMS <= 0 {
				continue
			}
			start := event.TimeMS + acc.OffsetMS
			notes = append(notes, accompanimentNote{start, start + acc.DurationMS, freq, acc.Tied})
		}
	}
	slices.SortStableFunc(notes, func(a, b accompanimentNote) int { return cmp.Compare(a.startMS, b.startMS) })

	type track struct {
		segs  []Segment
		endMS int64
	}
	var tracks []*track

nextNote:
	for _, n := range notes {
		freqs := []float64{n.freq}
		if n.tied {
			for _, t := range tracks {
				last := &t.segs[len(t.segs)-1]
				if t.endMS == n.startMS && slices.Equal(last.Freqs, freqs) {
					last.DurationMS += n.endMS - n.startMS
					t.endMS = n.endMS
					continue nextNote
				}
			}
		}

		var free *track
		for _, t := range tracks {
			if t.endMS <= n.startMS {
				free = t
				break
			}
		}
		if free == nil {
			free = &track{}
			tracks = append(tracks, free)
		}
		if gap := n.startMS - free.endMS; gap > 0 {
			free.segs = append(free.segs, Segment{DurationMS: gap})
		}
		free.segs = append(free.segs, Segment{Freqs: freqs, DurationMS: n.endMS - n.startMS})
		free.endMS = n.endMS
	}

	out := make([][]Segment, len(tracks))
	for i, t := range tracks {
		out[i] = t.segs
	}
	return out
}

func chordOf(ev *model.TimelineEvent) string {
	if ev == nil {
		return ""
	}
	if ev.ChordStr != "" {
		return ev.ChordStr
	}
	if ev.Chord != nil {
		return ev.Chord.Name
	}
	return ""
}
