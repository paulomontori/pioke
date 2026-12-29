package parser

import (
	"cmp"
	"slices"
	"strings"

	"pioke/pkg/model"
	"pioke/pkg/songfile"
)

const (
	defaultMelodyVelocity        = 100
	defaultAccompanimentVelocity = 80
)

// FromSong translates a JSON or YAML song, already validated by ParseSong, into model.Karaoke. It
// does not change s.
//
// What a hand-written file may bring against the rules of Karaoke is fixed here: items out of order
// are sorted, notes without a duration or a known pitch are left out, and a melody note ends where
// the next one starts.
func FromSong(s *songfile.Song) *model.Karaoke {
	k := &model.Karaoke{Title: s.Title, Artist: s.Artist, Key: s.Key, TimeSig: s.TimeSig}
	if s.BPM > 0 {
		k.Tempos = []model.Tempo{{BPM: float64(s.BPM)}}
	}

	events := slices.Clone(s.Timeline)
	slices.SortStableFunc(events, func(a, b songfile.TimelineEvent) int { return cmp.Compare(a.TimeMS, b.TimeMS) })

	t := songTranslator{k: k, tracks: map[trackKey]int{}}
	for i := range events {
		t.add(&events[i])
	}
	tidy(k)
	return k
}

type trackKey struct {
	program int
	drums   bool
}

type songTranslator struct {
	k      *model.Karaoke
	tracks map[trackKey]int // index in k.Tracks
}

func (t *songTranslator) add(ev *songfile.TimelineEvent) {
	k := t.k
	start, dur, ok := clip(ev.TimeMS, cmp.Or(max(ev.DurationMS, 0), songfile.DefaultEventDurationMS))
	if !ok {
		return
	}
	k.DurationMS = max(k.DurationMS, start+dur)

	hasPitch := false
	for _, syl := range ev.Syllables {
		hasPitch = t.addSyllable(ev.TimeMS+syl.OffsetMS, syl) || hasPitch
	}
	for _, note := range ev.Accompaniment {
		t.addAccompaniment(ev.TimeMS+note.OffsetMS, note)
	}

	if len(ev.Syllables) == 0 {
		text := ev.Lyric
		if text == "" && ev.Lyrics != nil {
			text = ev.Lyrics.Text
		}
		if strings.HasPrefix(strings.TrimSpace(text), "[") {
			t.addSection(start, dur, strings.TrimSpace(text))
		} else if text != "" {
			k.Lyrics = append(k.Lyrics, model.Syllable{StartMS: start, DurationMS: dur, Text: text})
		}
	}

	chord := ev.ChordStr
	if chord == "" && ev.Chord != nil {
		chord = ev.Chord.Name
	}
	if chord != "" {
		// The chord sounds if nothing else fills the part, or in place of a melody without pitch.
		sounds := !hasPitch && (len(ev.Syllables) > 0 || len(ev.Accompaniment) == 0)
		k.Chords = append(k.Chords, model.Chord{StartMS: start, DurationMS: dur, Name: chord, Sounds: sounds})
	}
}

// addSyllable adds the lyrics and the note of a syllable, and tells whether it has a pitch.
func (t *songTranslator) addSyllable(startMS int64, syl songfile.Syllable) (hasPitch bool) {
	k := t.k
	index := -1
	if syl.Text != "" {
		if start, dur, ok := clip(startMS, cmp.Or(max(syl.DurationMS, 0), songfile.DefaultEventDurationMS)); ok {
			index = len(k.Lyrics)
			k.Lyrics = append(k.Lyrics, model.Syllable{StartMS: start, DurationMS: dur, Text: syl.Text})
		}
	}
	key, ok := pitchKey(syl.Pitch)
	if !ok {
		return false
	}
	start, dur, ok := clip(startMS, syl.DurationMS)
	if !ok {
		return true
	}
	if k.MelodyProgram == 0 {
		k.MelodyProgram = min(max(syl.Program, 0), 128)
	}
	// Continuation of a tied note: it is the same note, without a new attack.
	if n := len(k.Melody); syl.Tied && n > 0 && k.Melody[n-1].Key == key && k.Melody[n-1].StartMS+k.Melody[n-1].DurationMS == start {
		k.Melody[n-1].DurationMS += dur
		return true
	}
	k.Melody = append(k.Melody, model.Note{StartMS: start, DurationMS: dur, Key: key, Velocity: velocityOr(syl.Velocity, defaultMelodyVelocity), Syllable: index})
	return true
}

func (t *songTranslator) addAccompaniment(startMS int64, src songfile.Syllable) {
	start, dur, ok := clip(startMS, src.DurationMS)
	if !ok {
		return
	}
	id := trackKey{program: min(max(src.Program, 1), 128)}
	key := src.Drum
	if src.Drum > 0 {
		id = trackKey{drums: true}
	} else if key, ok = pitchKey(src.Pitch); !ok {
		return
	}
	if key > 127 {
		return
	}
	i, ok := t.tracks[id]
	if !ok {
		i = len(t.k.Tracks)
		t.tracks[id] = i
		t.k.Tracks = append(t.k.Tracks, model.Track{Program: id.program, Drums: id.drums})
	}
	notes := t.k.Tracks[i].Notes
	if src.Tied && !id.drums {
		for j := len(notes) - 1; j >= 0; j-- {
			if notes[j].Key == key && notes[j].StartMS+notes[j].DurationMS == start {
				notes[j].DurationMS += dur
				return
			}
		}
	}
	t.k.Tracks[i].Notes = append(notes, model.Note{StartMS: start, DurationMS: dur, Key: key, Velocity: velocityOr(src.Velocity, defaultAccompanimentVelocity), Syllable: -1})
}

// addSection joins consecutive repeats of the same marker: chord files repeat it at every chord.
func (t *songTranslator) addSection(start, dur int64, name string) {
	k := t.k
	if n := len(k.Sections); n > 0 && k.Sections[n-1].Name == name {
		last := &k.Sections[n-1]
		sungSince := len(k.Lyrics) > 0 && k.Lyrics[len(k.Lyrics)-1].StartMS >= last.StartMS
		if !sungSince {
			last.DurationMS = max(last.DurationMS, start+dur-last.StartMS)
			return
		}
	}
	k.Sections = append(k.Sections, model.Section{StartMS: start, DurationMS: dur, Name: name})
}
