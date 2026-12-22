package playback

import (
	"strings"

	"pioke/pkg/model"
)

// leadInMS é quanto tempo de introdução basta para a pessoa se preparar. Com menos que isso, a música só
// começa depois de uma contagem (ver Options.LeadIn).
const leadInMS = 3000

// needsLeadIn informa se a letra começa logo no início da música.
func needsLeadIn(s *model.Song) bool {
	start, ok := firstLyricMS(s)
	return ok && start < leadInMS
}

// firstLyricMS retorna quando a letra começa; ok é false numa música sem letra.
func firstLyricMS(s *model.Song) (ms int64, ok bool) {
	for _, ev := range s.Timeline {
		for _, syl := range ev.Syllables {
			if strings.TrimSpace(syl.Text) != "" {
				return ev.TimeMS + syl.OffsetMS, true
			}
		}
		// Um marcador como "[INTRO]" não é letra.
		if lyric := strings.TrimSpace(ev.Lyric); len(ev.Syllables) == 0 && lyric != "" && !strings.HasPrefix(lyric, "[") {
			return ev.TimeMS, true
		}
	}
	return 0, false
}
