package synth

import (
	"cmp"
	"math"
	"slices"

	"pioke/pkg/model"
)

// RenderSong synthesizes a song's full timeline into a single 16-bit stereo PCM buffer, combining
// the melody (Melody) and the accompaniment (Tracks). Each line is synthesized separately, to keep
// the phase continuous between neighboring notes of the same line, and then added.
func RenderSong(s *model.Karaoke) []byte { return renderSong(s, addSequence, 1) }

func renderSong(s *model.Karaoke, render sequenceRenderer, guideGain float64) []byte {
	return mix(render, BuildSegments(s), guideGain, buildAccompanimentTracks(s), accompanimentGain, 0)
}

// RenderBackingWithTimbre synthesizes the song without the guide melody, for those who sing with
// speakers and record: the microphone would pick up the guide and it would count as singing. It
// plays the accompaniment voices or, if the song has none, the chords. The audio always lasts as
// long as the song.
func RenderBackingWithTimbre(s *model.Karaoke, timbre Timbre) []byte {
	return StreamSong(s, timbre, 0).Bytes()
}

// renderLight generates the song with one of the timbres that do not use samples.
func renderLight(s *model.Karaoke, timbre Timbre, guideGain float64) []byte {
	render := sequenceRenderer(addSequence)
	if timbre == TimbreKarplus {
		render = addSequenceKS
	}
	if guideGain > 0 {
		return renderSong(s, render, guideGain)
	}
	accompaniment := buildAccompanimentTracks(s)
	if len(accompaniment) == 0 {
		accompaniment = [][]Segment{chordSegments(s.Chords)}
	}
	return mix(render, nil, 0, accompaniment, backingGain, s.DurationMS)
}

// line builds a line of segments from sounds ordered by start, with silence in the gaps.
type line struct {
	segs  []Segment
	endMS int64
}

// add appends a sound. If it starts before the previous one ends, only what is left of it is
// played, so as not to delay the following ones.
func (l *line) add(start, end int64, freqs []float64) {
	if start > l.endMS {
		l.segs = append(l.segs, Segment{DurationMS: start - l.endMS})
		l.endMS = start
	}
	if end > l.endMS {
		l.segs = append(l.segs, Segment{Freqs: freqs, DurationMS: end - l.endMS})
		l.endMS = end
	}
}

// chordSegments produces a line with only the chords.
func chordSegments(chords []model.Chord) []Segment {
	var l line
	for _, c := range chords {
		l.add(c.StartMS, c.StartMS+c.DurationMS, GetChordFrequencies(c.Name))
	}
	return l.segs
}

// BuildSegments converts the guide melody into a line of segments. The chords that play along with
// the guide (see model.Chord.Sounds) go in the same line, in the parts without a melody.
func BuildSegments(s *model.Karaoke) []Segment {
	var l line
	chords := s.Chords
	chordsUntil := func(ms int64) {
		for len(chords) > 0 && chords[0].StartMS < ms {
			if c := chords[0]; c.Sounds {
				l.add(c.StartMS, min(c.StartMS+c.DurationMS, ms), GetChordFrequencies(c.Name))
			}
			chords = chords[1:]
		}
	}
	for _, n := range s.Melody {
		chordsUntil(n.StartMS)
		l.add(n.StartMS, n.EndMS(), []float64{NoteToFrequency(n.Key)})
	}
	chordsUntil(math.MaxInt64)
	return l.segs
}

// buildAccompanimentTracks converts the accompaniment, except the percussion, into lines of
// segments.
//
// A line only holds one note at a time, and several notes can sound together. So each note goes to
// the first line that is already free at the moment it starts, opening another when all of them are
// busy.
func buildAccompanimentTracks(s *model.Karaoke) [][]Segment {
	var notes []model.Note
	for _, t := range s.Tracks {
		if !t.Drums {
			notes = append(notes, t.Notes...)
		}
	}
	slices.SortStableFunc(notes, func(a, b model.Note) int {
		return cmp.Or(cmp.Compare(a.StartMS, b.StartMS), cmp.Compare(b.Key, a.Key))
	})

	var lines []*line
	for _, n := range notes {
		var free *line
		for _, l := range lines {
			if l.endMS <= n.StartMS {
				free = l
				break
			}
		}
		if free == nil {
			free = &line{}
			lines = append(lines, free)
		}
		free.add(n.StartMS, n.EndMS(), []float64{NoteToFrequency(n.Key)})
	}

	out := make([][]Segment, len(lines))
	for i, l := range lines {
		out[i] = l.segs
	}
	return out
}
