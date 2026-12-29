package parser

import (
	"cmp"
	"slices"

	"pioke/pkg/model"
	"pioke/pkg/synth"
)

// tidy puts everything in order, removes the overlaps from the melody and makes the duration cover
// all the notes and syllables.
func tidy(k *model.Karaoke) {
	// Sort the lyrics along with the indexes the melody keeps.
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
				continue // two notes together: the first one is sung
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

// clip removes the part of a stretch that would fall before the start of the song; ok is false if
// nothing is left.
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
