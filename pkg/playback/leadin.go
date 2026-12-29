package playback

import "pioke/pkg/model"

// leadInMS is how much introduction is enough for the person to get ready. With less than that, the
// song only starts after a countdown (see Options.LeadIn).
const leadInMS = 3000

// needsLeadIn tells whether the lyrics start right at the beginning of the song.
func needsLeadIn(s *model.Karaoke) bool {
	start, ok := s.FirstLyricMS()
	return ok && start < leadInMS
}
