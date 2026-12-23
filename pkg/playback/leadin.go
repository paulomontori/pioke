package playback

import "pioke/pkg/model"

// leadInMS é quanto tempo de introdução basta para a pessoa se preparar. Com menos que isso, a música só
// começa depois de uma contagem (ver Options.LeadIn).
const leadInMS = 3000

// needsLeadIn informa se a letra começa logo no início da música.
func needsLeadIn(s *model.Karaoke) bool {
	start, ok := s.FirstLyricMS()
	return ok && start < leadInMS
}
