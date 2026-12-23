package synth

import (
	"fmt"
	"slices"
	"strings"

	"pioke/pkg/model"
	"pioke/pkg/songfile"
)

// DescribeSound lista o que vai para o sintetizador: as notas do timbre real e as linhas dos outros
// dois, com e sem a melodia guia. Fica aqui para o teste externo alcançar as funções internas.
func DescribeSound(s *songfile.Song) string {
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
	describeNotes("real: acordes", segmentNotes(buildChordSegments(s), chordProgram))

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

func noteLines(notes []realNote) string {
	lines := make([]string, len(notes))
	for i, n := range notes {
		if n.drum {
			n.program = 0
		}
		lines[i] = fmt.Sprintf("%+v", n)
	}
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}

// As funções abaixo descrevem o mesmo som a partir de songfile.Song e de model.Karaoke.

func DescribeTracks(s *songfile.Song) string { return noteLines(accompanimentNotes(s)) }

func DescribeKaraokeTracks(k *model.Karaoke) string {
	var notes []realNote
	for _, tr := range k.Tracks {
		for _, n := range tr.Notes {
			notes = append(notes, realNote{startMS: n.StartMS, endMS: n.StartMS + n.DurationMS, key: n.Key, velocity: n.Velocity, program: tr.Program, drum: tr.Drums})
		}
	}
	return noteLines(notes)
}

// chordNotes toca as cifras em sequência.
func chordNotes(chords []model.Chord) string {
	var notes []realNote
	for _, c := range chords {
		for _, f := range GetChordFrequencies(c.Name) {
			notes = append(notes, realNote{startMS: c.StartMS, endMS: c.StartMS + c.DurationMS, key: FrequencyToNote(f)})
		}
	}
	return noteLines(notes)
}

func DescribeKaraokeChords(k *model.Karaoke, guide bool) string {
	var chords []model.Chord
	for _, c := range k.Chords {
		if !guide || c.Sounds {
			chords = append(chords, c)
		}
	}
	return chordNotes(chords)
}

func describeSegments(segments []Segment, chordsOnly bool) string {
	var notes []realNote
	var at int64
	for _, seg := range segments {
		if len(seg.Freqs) > 1 || !chordsOnly {
			for _, f := range seg.Freqs {
				notes = append(notes, realNote{startMS: at, endMS: at + seg.DurationMS, key: FrequencyToNote(f)})
			}
		}
		at += seg.DurationMS
	}
	return noteLines(notes)
}

func DescribeChords(s *songfile.Song) string { return describeSegments(buildChordSegments(s), false) }

func DescribeGuideChords(s *songfile.Song) string { return describeSegments(BuildSegments(s), true) }
