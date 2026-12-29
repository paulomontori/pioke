package playback

import (
	"slices"

	"pioke/pkg/model"
)

// Until returns the part of s that had already been sung at the moment ms, to score an interrupted
// song: the note that was halfway through and the following ones are left out. ms <= 0 means the
// whole song. It does not change s.
func Until(s *model.Karaoke, ms int64) *model.Karaoke {
	if ms <= 0 {
		return s
	}
	out := *s
	out.Melody = slices.DeleteFunc(slices.Clone(s.Melody), func(n model.Note) bool { return n.EndMS() > ms })
	return &out
}

// stoppedBeforeSinging tells whether the song was interrupted before the first note of the melody
// went by, when there is nothing to score.
func stoppedBeforeSinging(s *model.Karaoke, stoppedAtMS int64) bool {
	return len(Until(s, stoppedAtMS).Melody) == 0 && len(s.Melody) > 0
}
