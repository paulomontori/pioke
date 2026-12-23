package playback

import (
	"reflect"
	"testing"

	"pioke/pkg/songfile"
)

func arrangeSong() *songfile.Song {
	return &songfile.Song{
		Key: "C", BPM: 90,
		Timeline: []songfile.TimelineEvent{
			{DurationMS: 1001, ChordStr: "C", Syllables: []songfile.Syllable{
				{Text: "a", DurationMS: 333, Pitch: "C4"}, {Text: "b", OffsetMS: 333, DurationMS: 668, Pitch: "E4"},
			}},
			{TimeMS: 1001, DurationMS: 777, Chord: &songfile.ChordEvent{Name: "G7/B"}, Accompaniment: []songfile.Syllable{
				{DurationMS: 100, Drum: 38, Velocity: 90}, {OffsetMS: 100, DurationMS: 677, Pitch: "G2", Program: 33},
			}},
		},
	}
}

func TestArrange(t *testing.T) {
	s := arrangeSong()
	got := Options{Transpose: 3, Speed: 80}.Arrange(s)
	if !reflect.DeepEqual(s, arrangeSong()) {
		t.Fatal("a música original foi alterada")
	}
	if got.Key != "Eb" || got.BPM != 72 {
		t.Errorf("tom %s e BPM %d, esperado Eb e 72", got.Key, got.BPM)
	}
	first, second := got.Timeline[0], got.Timeline[1]
	if first.ChordStr != "Eb" || second.Chord.Name != "Bb7/D" {
		t.Errorf("cifras %q e %q", first.ChordStr, second.Chord.Name)
	}
	if a, b := first.Syllables[0], first.Syllables[1]; a.Pitch != "D#4" || b.Pitch != "G4" || a.DurationMS != b.OffsetMS || b.OffsetMS+b.DurationMS != first.DurationMS {
		t.Errorf("sílabas = %+v", first.Syllables)
	}
	if first.DurationMS != second.TimeMS || got.TotalDurationMS() != 2223 {
		t.Errorf("tempos: %d, %d, total %d", first.DurationMS, second.TimeMS, got.TotalDurationMS())
	}
	drum, bass := second.Accompaniment[0], second.Accompaniment[1]
	if drum.Drum != 38 || drum.Pitch != "" || drum.Velocity != 90 {
		t.Errorf("a percussão não tem tom: %+v", drum)
	}
	if bass.Pitch != "A#2" || bass.Program != 33 || bass.OffsetMS != drum.DurationMS {
		t.Errorf("baixo = %+v", bass)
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
