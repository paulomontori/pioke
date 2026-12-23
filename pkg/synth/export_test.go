package synth

import (
	"fmt"
	"slices"
	"strings"

	"pioke/pkg/model"
)

// DescribeSound lista o que vai para o sintetizador: as notas do timbre real e as linhas dos outros
// dois, com e sem a melodia guia. Fica aqui para o teste externo alcançar as funções internas.
func DescribeSound(s *model.Karaoke) string {
	var b strings.Builder

	describeNotes := func(title string, notes []realNote) {
		lines := make([]string, len(notes))
		for i, n := range notes {
			kind := fmt.Sprintf("programa %d", n.program)
			if n.drum {
				kind = "percussão"
			}
			lines[i] = fmt.Sprintf("%7d %7d tecla %d vel %d %s", n.startMS, n.endMS, n.key, n.velocity, kind)
		}
		slices.Sort(lines) // a ordem entre notas simultâneas não importa
		fmt.Fprintf(&b, "# %s\n%s\n", title, strings.Join(lines, "\n"))
	}
	describeNotes("real: melodia", melodyNotes(s))
	describeNotes("real: acompanhamento", accompanimentNotes(s))
	describeNotes("real: acordes", segmentNotes(chordSegments(s.Chords), chordProgram))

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
	describeTracks("leves: melodia", BuildSegments(s))
	describeTracks("leves: acompanhamento", buildAccompanimentTracks(s)...)
	return b.String()
}
