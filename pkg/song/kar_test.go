package song

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pioke/pkg/golden"
	"pioke/pkg/model"
	"pioke/pkg/scoring"
	"pioke/pkg/smf"
	"pioke/pkg/smf/smftest"
)

// writeKar writes a song as a typical .kar: the lyrics in one track and the melody among the
// others, with no name to identify it. One tick is worth 1 ms.
//
// looseMS shifts each syllable by up to that much, both ways: whoever marks the lyrics by hand does
// not hit the exact moment of the note.
func writeKar(t *testing.T, k *model.Karaoke, looseMS int64) string {
	t.Helper()
	r := rand.New(rand.NewPCG(1, 2))
	f := &smf.File{Format: 1, Division: smf.Division{TicksPerQuarter: 500}}
	words := smf.Track{Events: []smf.Event{smftest.Tempo(0, 120), smftest.Meta(0, smf.MetaText, "@KMIDI KARAOKE FILE"),
		smftest.Meta(0, smf.MetaText, "@T"+k.Title), smftest.Meta(0, smf.MetaText, "@T"+k.Artist)}}
	for _, s := range k.Lyrics {
		at := s.StartMS
		if looseMS > 0 {
			at = max(at+r.Int64N(2*looseMS+1)-looseMS, 0)
		}
		words.Events = append(words.Events, smftest.Meta(at, smf.MetaText, s.Text))
	}
	f.Tracks = append(f.Tracks, words)

	channel := 0
	add := func(notes []model.Note, program int, drums bool) {
		ch := channel % 16
		if drums {
			ch = 9
		} else if channel++; channel == 9 {
			channel++
		}
		events := []smf.Event{smftest.Channel(0, smf.ProgramChange, ch, byte(max(program, 1)-1))}
		for _, n := range notes {
			events = append(events, smftest.Note(n.StartMS, n.DurationMS, ch, n.Key)...)
		}
		f.Tracks = append(f.Tracks, smf.Track{Events: events})
	}
	for i, tr := range k.Tracks {
		if i == 1 {
			add(k.Melody, k.MelodyProgram, false)
		}
		add(tr.Notes, tr.Program, tr.Drums)
	}
	if len(k.Tracks) < 2 {
		add(k.Melody, k.MelodyProgram, false)
	}
	path := filepath.Join(t.TempDir(), "song.kar")
	if err := os.WriteFile(path, smftest.Encode(f), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// Each score in the repository, written as a .kar, must be scored by the same melody and with the
// same lyrics.
func TestKarMatchesTheScore(t *testing.T) {
	for _, path := range golden.Songs(t) {
		if ext := filepath.Ext(path); ext != ".musicxml" && ext != ".mxl" {
			continue
		}
		t.Run(filepath.Base(path), func(t *testing.T) {
			want, err := LoadSong(path)
			if err != nil {
				t.Fatal(err)
			}
			got, err := LoadSong(writeKar(t, want, 0))
			if err != nil {
				t.Fatal(err)
			}
			if err := got.Validate(); err != nil {
				t.Fatal(err)
			}
			if got.Title != want.Title || got.Artist != want.Artist {
				t.Errorf("%q by %q, want %q by %q", got.Title, got.Artist, want.Title, want.Artist)
			}
			if text(got) != text(want) {
				t.Errorf("lyrics:\n%s\nwant:\n%s", text(got), text(want))
			}
			a, b := scoring.ExtractReferenceNotes(got), scoring.ExtractReferenceNotes(want)
			if len(a) != len(b) {
				t.Fatalf("%d notes in the melody, want %d", len(a), len(b))
			}
			for i := range a {
				a[i].Lyric, b[i].Lyric = strings.TrimSpace(a[i].Lyric), strings.TrimSpace(b[i].Lyric)
				if a[i] != b[i] {
					t.Fatalf("note %d: %+v, want %+v", i, a[i], b[i])
				}
			}
			if len(got.Tracks) != len(want.Tracks) {
				t.Errorf("%d tracks, want %d", len(got.Tracks), len(want.Tracks))
			}
		})
	}
}

// With the lyrics up to 60 ms off, the right melody is still picked.
func TestKarMelodyWithLooseLyrics(t *testing.T) {
	for _, path := range golden.Songs(t) {
		if ext := filepath.Ext(path); ext != ".musicxml" && ext != ".mxl" {
			continue
		}
		want, err := LoadSong(path)
		if err != nil {
			t.Fatal(err)
		}
		got, err := LoadSong(writeKar(t, want, 60))
		if err != nil {
			t.Fatal(err)
		}
		same := slices.EqualFunc(got.Melody, want.Melody, func(a, b model.Note) bool { return a.StartMS == b.StartMS && a.Key == b.Key })
		if !same {
			t.Errorf("%s: wrong melody (%d notes, want %d)", filepath.Base(path), len(got.Melody), len(want.Melody))
		}
		sung := 0
		for _, n := range got.Melody {
			if n.Syllable >= 0 {
				sung++
			}
		}
		if sung < len(want.Lyrics)*95/100 {
			t.Errorf("%s: only %d of %d syllables have a note", filepath.Base(path), sung, len(want.Lyrics))
		}
	}
}

func text(k *model.Karaoke) string {
	var b strings.Builder
	for _, s := range k.Lyrics {
		b.WriteString(s.Text)
	}
	return strings.TrimSpace(b.String())
}

func TestLibraryFindsMidiFiles(t *testing.T) {
	dir := t.TempDir()
	kar, err := os.ReadFile(writeKar(t, &model.Karaoke{Title: "Um", Tracks: []model.Track{{Program: 1, Notes: []model.Note{{DurationMS: 100, Key: 60}}}}}, 0))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.kar", "B.MID", "c.midi"} {
		if err := os.WriteFile(filepath.Join(dir, name), kar, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	items, err := NewLibrary(dir).Scan()
	if err != nil || len(items) != 3 || items[0].Title != "Um" || items[0].HasLyrics {
		t.Errorf("%+v, %v", items, err)
	}
}

// The list reads MIDI files by a shorter path, which must give the same data.
func TestKarHeaderMatchesSong(t *testing.T) {
	path := golden.Songs(t)[0]
	for _, p := range golden.Songs(t) {
		if filepath.Ext(p) == ".kar" {
			path = p
		}
	}
	meta, err := LoadMetadata(path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := LoadSong(path)
	if err != nil {
		t.Fatal(err)
	}
	want := SongMetadata{FilePath: path, Title: s.Title, Artist: s.Artist, BPM: s.BPM(), Key: s.Key, HasLyrics: len(s.Lyrics) > 0}
	if *meta != want {
		t.Errorf("%+v, want %+v", *meta, want)
	}
}
