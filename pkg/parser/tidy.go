package parser

import (
	"cmp"
	"slices"

	"pioke/pkg/model"
	"pioke/pkg/synth"
)

// tidy põe tudo em ordem, tira as sobreposições da melodia e faz a duração cobrir todas as notas e sílabas.
func tidy(k *model.Karaoke) {
	// Ordena a letra levando junto os índices que a melodia guarda.
	order := make([]int, len(k.Lyrics))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(k.Lyrics[a].StartMS, k.Lyrics[b].StartMS) })
	sorted, moved := make([]model.Syllable, len(order)), make([]int, len(order))
	for to, from := range order {
		sorted[to], moved[from] = k.Lyrics[from], to
	}
	if len(sorted) > 0 {
		k.Lyrics = sorted
	}
	for i := range k.Melody {
		if n := &k.Melody[i]; n.Syllable >= 0 {
			n.Syllable = moved[n.Syllable]
		}
	}

	byStart := func(a, b model.Note) int { return cmp.Compare(a.StartMS, b.StartMS) }
	slices.SortStableFunc(k.Melody, byStart)
	var melody []model.Note
	for _, n := range k.Melody {
		if last := len(melody) - 1; last >= 0 {
			if melody[last].StartMS == n.StartMS {
				continue // duas notas juntas: canta-se a primeira
			}
			melody[last].DurationMS = min(melody[last].DurationMS, n.StartMS-melody[last].StartMS)
		}
		melody = append(melody, n)
	}
	k.Melody = melody

	end := func(start, dur int64) { k.DurationMS = max(k.DurationMS, start+dur) }
	for _, n := range k.Melody {
		end(n.StartMS, n.DurationMS)
	}
	for _, s := range k.Lyrics {
		end(s.StartMS, s.DurationMS)
	}
	for _, tr := range k.Tracks {
		slices.SortStableFunc(tr.Notes, byStart)
		for _, n := range tr.Notes {
			end(n.StartMS, n.DurationMS)
		}
	}
}

// clip tira a parte de um trecho que ficaria antes do início da música; ok é false se não sobra nada.
func clip(start, dur int64) (int64, int64, bool) {
	if start < 0 {
		start, dur = 0, start+dur
	}
	return start, dur, dur > 0
}

func pitchKey(pitch string) (int, bool) {
	freq, ok := synth.NoteNameToFrequency(pitch)
	if !ok {
		return 0, false
	}
	key := synth.FrequencyToNote(freq)
	return key, key >= 0 && key <= 127
}

func velocityOr(v, fallback int) int {
	if v <= 0 {
		return fallback
	}
	return min(v, 127)
}
