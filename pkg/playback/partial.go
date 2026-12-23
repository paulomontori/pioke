package playback

import (
	"pioke/pkg/scoring"
	"pioke/pkg/songfile"
)

// Until retorna a parte de s que já tinha sido cantada no instante ms, para avaliar uma música
// interrompida: a nota que estava no meio e as seguintes ficam de fora. ms <= 0 significa a música
// inteira. Não altera s.
func Until(s *songfile.Song, ms int64) *songfile.Song {
	if ms <= 0 {
		return s
	}
	out := *s
	out.Timeline = nil
	for _, ev := range s.Timeline {
		var sung []songfile.Syllable
		for _, syl := range ev.Syllables {
			if ev.TimeMS+syl.OffsetMS+syl.DurationMS <= ms {
				sung = append(sung, syl)
			}
		}
		ev.Syllables = sung
		out.Timeline = append(out.Timeline, ev)
	}
	return &out
}

// stoppedBeforeSinging informa se a música foi interrompida antes de passar a primeira nota da melodia,
// quando não há o que avaliar.
func stoppedBeforeSinging(s *songfile.Song, stoppedAtMS int64) bool {
	return len(scoring.ExtractReferenceNotes(Until(s, stoppedAtMS))) == 0 && len(scoring.ExtractReferenceNotes(s)) > 0
}
