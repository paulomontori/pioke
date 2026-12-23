package parser

import (
	"math/rand/v2"
	"reflect"
	"testing"

	"pioke/pkg/model"
	"pioke/pkg/songfile"
)

func fromEvents(t *testing.T, events ...songfile.TimelineEvent) *model.Karaoke {
	t.Helper()
	k := FromSong(&songfile.Song{Title: "T", BPM: 120, Timeline: events})
	if err := k.Validate(); err != nil {
		t.Fatal(err)
	}
	return k
}

func expect(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n  %+v\nesperava:\n  %+v", what, got, want)
	}
}

func TestFromSongMelodyAndLyrics(t *testing.T) {
	k := fromEvents(t,
		songfile.TimelineEvent{TimeMS: 1000, DurationMS: 1000, ChordStr: "C", Syllables: []songfile.Syllable{
			{Text: "lá ", DurationMS: 500, Pitch: "C4", Program: 41},
			{OffsetMS: 500, DurationMS: 500, Pitch: "D4", Velocity: 70},
		}},
		songfile.TimelineEvent{TimeMS: 2000, DurationMS: 1000, Syllables: []songfile.Syllable{
			{DurationMS: 250, Pitch: "D4", Tied: true},
			{Text: "fala", OffsetMS: 250, DurationMS: 750},
		}})
	expect(t, "melodia", k.Melody, []model.Note{
		{StartMS: 1000, DurationMS: 500, Key: 60, Velocity: 100, Syllable: 0},
		{StartMS: 1500, DurationMS: 750, Key: 62, Velocity: 70, Syllable: -1}, // a ligada foi unida
	})
	expect(t, "letra", k.Lyrics, []model.Syllable{{StartMS: 1000, DurationMS: 500, Text: "lá "}, {StartMS: 2250, DurationMS: 750, Text: "fala"}})
	expect(t, "cifras", k.Chords, []model.Chord{{StartMS: 1000, DurationMS: 1000, Name: "C"}})
	expect(t, "instrumento", k.MelodyProgram, 41)
	expect(t, "andamento", k.Tempos, []model.Tempo{{BPM: 120}})
}

func TestFromSongChordsAndSections(t *testing.T) {
	k := fromEvents(t,
		songfile.TimelineEvent{DurationMS: 1000, Lyric: "[INTRO]", ChordStr: "C"},
		songfile.TimelineEvent{TimeMS: 1000, DurationMS: 1000, Lyric: "[INTRO]", ChordStr: "G"},
		songfile.TimelineEvent{TimeMS: 2000, DurationMS: 1000, Lyric: "canta", Chord: &songfile.ChordEvent{Name: "Am"}},
		songfile.TimelineEvent{TimeMS: 3000, DurationMS: 1000, ChordStr: "F", Accompaniment: []songfile.Syllable{{DurationMS: 100, Pitch: "C3"}}},
		songfile.TimelineEvent{TimeMS: 4000, DurationMS: 1000, ChordStr: "E", Syllables: []songfile.Syllable{{Text: "fala", DurationMS: 1000}}},
		songfile.TimelineEvent{TimeMS: 5000, DurationMS: 1000, Lyric: "[INTRO]"})
	expect(t, "trechos", k.Sections, []model.Section{{DurationMS: 2000, Name: "[INTRO]"}, {StartMS: 5000, DurationMS: 1000, Name: "[INTRO]"}})
	var sounds []bool
	for _, c := range k.Chords {
		sounds = append(sounds, c.Sounds)
	}
	expect(t, "cifras que soam", sounds, []bool{true, true, true, false, true})
	if len(k.Melody) != 0 {
		t.Errorf("melodia inesperada: %+v", k.Melody)
	}
}

func TestFromSongTracks(t *testing.T) {
	k := fromEvents(t, songfile.TimelineEvent{DurationMS: 1000, Accompaniment: []songfile.Syllable{
		{OffsetMS: 500, DurationMS: 100, Pitch: "E3", Program: 34},
		{DurationMS: 500, Pitch: "C3", Program: 34, Velocity: 90},
		{DurationMS: 50, Drum: 38},
		{DurationMS: 100, Pitch: "não é nota"},
		{OffsetMS: 600, DurationMS: 900, Pitch: "E3", Program: 34, Tied: true},
	}})
	expect(t, "faixas", k.Tracks, []model.Track{
		{Program: 34, Notes: []model.Note{{DurationMS: 500, Key: 48, Velocity: 90, Syllable: -1}, {StartMS: 500, DurationMS: 1000, Key: 52, Velocity: 80, Syllable: -1}}},
		{Drums: true, Notes: []model.Note{{DurationMS: 50, Key: 38, Velocity: 80, Syllable: -1}}},
	})
	expect(t, "duração", k.DurationMS, int64(1500)) // a última nota passa do fim do evento
}

// Um arquivo escrito à mão pode ter qualquer coisa: o resultado precisa valer mesmo assim.
func TestFromSongAlwaysValid(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	pitches := []string{"", "C4", "D4", "D4", "Bb3", "x", "C-9", "G99"}
	texts := []string{"", " ", "lá", "[SOLO]"}
	notes := func() []songfile.Syllable {
		var out []songfile.Syllable
		for range r.IntN(5) {
			out = append(out, songfile.Syllable{Text: texts[r.IntN(3)], OffsetMS: r.Int64N(1500) - 300, DurationMS: r.Int64N(900) - 100, Pitch: pitches[r.IntN(len(pitches))],
				Tied: r.IntN(3) == 0, Program: r.IntN(140) - 5, Velocity: r.IntN(150) - 10, Drum: r.IntN(3) * r.IntN(140)})
		}
		return out
	}
	for range 3000 {
		s := &songfile.Song{Title: "T"}
		for range r.IntN(6) {
			s.Timeline = append(s.Timeline, songfile.TimelineEvent{TimeMS: r.Int64N(4000) - 500, DurationMS: r.Int64N(1500) - 200,
				Lyric: texts[r.IntN(4)], ChordStr: []string{"", "C", "?"}[r.IntN(3)], Syllables: notes(), Accompaniment: notes()})
		}
		if err := FromSong(s).Validate(); err != nil {
			t.Fatalf("%v\n%+v", err, s.Timeline)
		}
	}
}
