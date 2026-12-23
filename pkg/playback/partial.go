package playback

import (
	"slices"

	"pioke/pkg/model"
)

// Until retorna a parte de s que já tinha sido cantada no instante ms, para avaliar uma música
// interrompida: a nota que estava no meio e as seguintes ficam de fora. ms <= 0 significa a música
// inteira. Não altera s.
func Until(s *model.Karaoke, ms int64) *model.Karaoke {
	if ms <= 0 {
		return s
	}
	out := *s
	out.Melody = slices.DeleteFunc(slices.Clone(s.Melody), func(n model.Note) bool { return n.EndMS() > ms })
	return &out
}

// stoppedBeforeSinging informa se a música foi interrompida antes de passar a primeira nota da melodia,
// quando não há o que avaliar.
func stoppedBeforeSinging(s *model.Karaoke, stoppedAtMS int64) bool {
	return len(Until(s, stoppedAtMS).Melody) == 0 && len(s.Melody) > 0
}
