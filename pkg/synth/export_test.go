package synth

import (
	"fmt"
	"slices"
	"strings"

	"pioke/pkg/model"
)

// DescribeSound lists what goes to the synthesizer: the notes of the real timbre and the lines of
// the other two, with and without the guide melody. It is here so that the external test can reach
// the internal functions.
func DescribeSound(s *model.Karaoke) string {
	var b strings.Builder

	describeNotes := func(title string, notes []realNote) {
		lines := make([]string, len(notes))
		for i, n := range notes {
			kind := fmt.Sprintf("program %d", n.program)
			if n.drum {
				kind = "percussion"
			}
			lines[i] = fmt.Sprintf("%7d %7d key %d vel %d %s", n.startMS, n.endMS, n.key, n.velocity, kind)
		}
		slices.Sort(lines) // the order of simultaneous notes does not matter
		fmt.Fprintf(&b, "# %s\n%s\n", title, strings.Join(lines, "\n"))
	}
	describeNotes("real: melody", melodyNotes(s))
	describeNotes("real: accompaniment", accompanimentNotes(s))
	describeNotes("real: chords", segmentNotes(chordSegments(s.Chords), chordProgram))

	describeTracks := func(title string, tracks ...[]Segment) {
		var lines []string
		for _, segs := range tracks {
			var at int64
			for _, seg := range segs {
				if len(seg.Freqs) > 0 {
					lines = append(lines, fmt.Sprintf("%7d %7d %.2f", at, at+seg.DurationMS, seg.Freqs))
				}
				at += seg.DurationMS
			}
		}
		slices.Sort(lines)
		fmt.Fprintf(&b, "# %s\n%s\n", title, strings.Join(lines, "\n"))
	}
	describeTracks("light: melody", BuildSegments(s))
	describeTracks("light: accompaniment", buildAccompanimentTracks(s)...)
	return b.String()
}
