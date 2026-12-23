package playback

import (
	"reflect"
	"testing"

	"pioke/pkg/model"
	"pioke/pkg/parser"
	"pioke/pkg/songfile"
)

func arrangeSong() *model.Karaoke {
	return parser.FromSong(&songfile.Song{
		Title: "T", Key: "C", BPM: 90,
		Timeline: []songfile.TimelineEvent{
			{DurationMS: 1001, ChordStr: "C", Syllables: []songfile.Syllable{
				{Text: "a", DurationMS: 333, Pitch: "C4"}, {Text: "b", OffsetMS: 333, DurationMS: 668, Pitch: "E4"},
			}},
			{TimeMS: 1001, DurationMS: 777, Chord: &songfile.ChordEvent{Name: "G7/B"}, Accompaniment: []songfile.Syllable{
				{DurationMS: 100, Drum: 38, Velocity: 90}, {OffsetMS: 100, DurationMS: 677, Pitch: "G2", Program: 33},
			}},
		},
	})
}

func TestArrange(t *testing.T) {
	s := arrangeSong()
	got := Options{Transpose: 3, Speed: 80}.Arrange(s)
	if !reflect.DeepEqual(s, arrangeSong()) {
		t.Fatal("a música original foi alterada")
	}
	if err := got.Validate(); err != nil {
		t.Fatal(err)
	}
	if got.Key != "Eb" || got.BPM() != 72 || got.DurationMS != 2223 {
		t.Errorf("tom %s, BPM %d e duração %d; esperado Eb, 72 e 2223", got.Key, got.BPM(), got.DurationMS)
	}
	if want := []model.Chord{{DurationMS: 1251, Name: "Eb"}, {StartMS: 1251, DurationMS: 972, Name: "Bb7/D"}}; !reflect.DeepEqual(got.Chords, want) {
		t.Errorf("cifras = %+v", got.Chords)
	}
	if a, b := got.Melody[0], got.Melody[1]; a.Key != 63 || b.Key != 67 || a.EndMS() != b.StartMS || b.EndMS() != 1251 {
		t.Errorf("melodia = %+v", got.Melody)
	}
	if a, b := got.Lyrics[0], got.Lyrics[1]; a.EndMS() != b.StartMS || b.EndMS() != 1251 {
		t.Errorf("letra = %+v", got.Lyrics)
	}
	drums, bass := got.Tracks[0], got.Tracks[1]
	if n := drums.Notes[0]; n.Key != 38 || n.Velocity != 90 {
		t.Errorf("a percussão não tem tom: %+v", n)
	}
	if n := bass.Notes[0]; n.Key != 46 || bass.Program != 33 || n.StartMS != drums.Notes[0].EndMS() {
		t.Errorf("baixo = %+v", bass)
	}
}

// Nas velocidades extremas as notas curtas não podem sumir, se sobrepor nem passar do fim.
func TestArrangeKeepsSongsValid(t *testing.T) {
	s := &model.Karaoke{Title: "T", DurationMS: 5, Tempos: []model.Tempo{{BPM: 100}}, Tracks: []model.Track{{Program: 1}}}
	for i := range int64(5) {
		n := model.Note{StartMS: i, DurationMS: 1, Key: 60, Velocity: 80, Syllable: -1}
		s.Melody = append(s.Melody, n)
		s.Tracks[0].Notes = append(s.Tracks[0].Notes, n)
		s.Tracks[0].Controls = append(s.Tracks[0].Controls, model.Control{StartMS: i})
	}
	for _, o := range []Options{{Speed: MaxSpeed}, {Speed: MinSpeed}, {Transpose: MaxTranspose}} {
		got := o.Arrange(s)
		if err := got.Validate(); err != nil || len(got.Melody) != 5 {
			t.Errorf("%+v: %d notas, %v", o, len(got.Melody), err)
		}
	}
}

func TestArrangeKeepsOriginal(t *testing.T) {
	s := arrangeSong()
	for _, o := range []Options{{}, {Speed: 100}} {
		if o.Arrange(s) != s || o.ArrangementLabel() != "" {
			t.Errorf("%+v deveria manter a música", o)
		}
	}
	if got := (Options{Transpose: -2, Speed: 110}).ArrangementLabel(); got != "tom -2, 110%" {
		t.Errorf("descrição = %q", got)
	}
}
