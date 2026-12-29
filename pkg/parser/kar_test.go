package parser

import (
	"slices"
	"strings"
	"testing"

	"pioke/pkg/model"
	"pioke/pkg/smf"
	"pioke/pkg/smf/smftest"
)

// At 120 BPM and 480 ticks per quarter note, a quarter note lasts 500 ms.
const quarter = 480

func midiFile(tracks ...[]smf.Event) []byte {
	f := &smf.File{Format: 1, Division: smf.Division{TicksPerQuarter: quarter}}
	for _, t := range tracks {
		f.Tracks = append(f.Tracks, smf.Track{Events: t})
	}
	return smftest.Encode(f)
}

func parseMidi(t *testing.T, tracks ...[]smf.Event) *model.Karaoke {
	t.Helper()
	k, err := parseKarBytes(midiFile(tracks...), "From the file.kar")
	if err != nil {
		t.Fatal(err)
	}
	if err := k.Validate(); err != nil {
		t.Fatal(err)
	}
	return k
}

// words is a lyrics track with one text per quarter note.
func words(kind byte, texts ...string) []smf.Event {
	events := []smf.Event{smftest.Meta(0, smf.MetaText, "@KMIDI KARAOKE FILE")}
	for i, text := range texts {
		events = append(events, smftest.Meta(int64(i)*quarter, kind, text))
	}
	return events
}

// line is a track with one note per quarter note; 0 is a rest.
func line(name string, channel int, keys ...int) []smf.Event {
	events := []smf.Event{smftest.Meta(0, smf.MetaTrackName, name)}
	for i, key := range keys {
		if key > 0 {
			events = append(events, smftest.Note(int64(i)*quarter, quarter, channel, key)...)
		}
	}
	return events
}

func lyricTexts(k *model.Karaoke) string {
	var b strings.Builder
	for _, s := range k.Lyrics {
		b.WriteString([]string{"", "/", "\\"}[s.Break] + s.Text + "|")
	}
	return b.String()
}

func trackNames(k *model.Karaoke) []string {
	var out []string
	for _, t := range k.Tracks {
		out = append(out, t.Name)
	}
	return out
}

func TestKarBasics(t *testing.T) {
	k := parseMidi(t,
		[]smf.Event{smftest.Tempo(0, 120), smftest.Meta(0, smf.MetaTimeSig, "\x03\x02\x18\x08"), smftest.Meta(0, smf.MetaKeySig, "\xFF\x01")},
		append(words(smf.MetaText, "\\Ma", "ra", " can", "ta", "/bem"), smftest.Meta(0, smf.MetaText, "@TTítulo"), smftest.Meta(0, smf.MetaText, "@TArtista"), smftest.Meta(0, smf.MetaText, "@TOutro")),
		line("Baixo", 1, 40, 0, 0, 45, 0),
		line("Track 3", 3, 60, 62, 64, 65, 67),
	)
	if k.Title != "Título" || k.Artist != "Artista" || k.TimeSig != "3/4" || k.Key != "Dm" || k.BPM() != 120 {
		t.Errorf("data: %q, %q, %s, %s, %d", k.Title, k.Artist, k.TimeSig, k.Key, k.BPM())
	}
	if got := lyricTexts(k); got != "Ma|ra |can|ta |/bem|" {
		t.Errorf("lyrics: %s", got)
	}
	if got := melodyLine(k); got != "C4 0-500, D4 500-1000, E4 1000-1500, F4 1500-2000, G4 2000-2500" {
		t.Errorf("melody: %s", got)
	}
	for i, n := range k.Melody {
		if n.Syllable != i || k.Lyrics[i].DurationMS != 500 {
			t.Errorf("note %d: %+v with %+v", i, n, k.Lyrics[i])
		}
	}
	expect(t, "tracks", trackNames(k), []string{"Baixo"}) // the melody is not doubled
}

func TestKarTempoChanges(t *testing.T) {
	k := parseMidi(t, []smf.Event{smftest.Tempo(0, 120), smftest.Tempo(2*quarter, 60), smftest.Tempo(2*quarter, 30)},
		append(line("Piano", 0, 60, 62, 64, 65), smftest.Tempo(3*quarter, 120)))
	expect(t, "tempos", k.Tempos, []model.Tempo{{BPM: 120}, {StartMS: 1000, BPM: 30}, {StartMS: 3000, BPM: 120}})
	if got := describeNotes(accompaniment(k)); got != "C4 0-500, D4 500-1000, E4 1000-3000, F4 3000-3500" {
		t.Errorf("notes: %s", got)
	}
}

func TestKarLyricStyles(t *testing.T) {
	for name, tc := range map[string]struct {
		kind  byte
		texts []string
		want  string
	}{
		"kar":                       {smf.MetaText, []string{"\\A", "mor ", "/meu", " bem"}, "A|mor |/meu |bem|"},
		"lines at the end":          {smf.MetaLyric, []string{"A", "mor\r", "meu ", "bem\n", "\r\n", "vem"}, "A|mor |/meu |bem |/vem|"},
		"hyphens instead of spaces": {smf.MetaLyric, []string{"A-", "mor", "meu", "bem"}, "A|mor |meu |bem |"},
		"separate space":            {smf.MetaLyric, []string{"A", "mor", " ", "meu"}, "A|mor |meu|"},
		"whole lines":               {smf.MetaLyric, []string{"Amor meu", "vem cá", "agora sim"}, "Amor meu |/vem cá |/agora sim |"},
		"singing marks":             {smf.MetaText, []string{"\\que_é", " ~", " meu~", " \\bem\\vindo ", ">", "sim"}, "que é |meu |\\bem vindo |sim|"},
		"underscore as a hyphen":    {smf.MetaLyric, []string{"A_", "mor", "meu"}, "A|mor |meu |"},
		"slash in the middle":       {smf.MetaLyric, []string{"e/ou ", "não"}, "e/ou |não|"},
	} {
		k := parseMidi(t, words(tc.kind, tc.texts...), line("Piano", 0, 60))
		if got := lyricTexts(k); got != tc.want {
			t.Errorf("%s: %s, want %s", name, got, tc.want)
		}
	}
}

func TestKarLyricSource(t *testing.T) {
	melody := line("Voz", 0, 60, 62, 64)
	// In both types of event: only once.
	if got := lyricTexts(parseMidi(t, words(smf.MetaText, "um ", "dois ", "três"), words(smf.MetaLyric, "um ", "dois "), melody)); got != "um |dois |três|" {
		t.Errorf("repeated lyrics: %s", got)
	}
	// In an instrumental .mid, the credits are not lyrics.
	k := parseMidi(t, append(melody, smftest.Meta(0, smf.MetaText, "Sequenciado por Fulano"), smftest.Meta(quarter, smf.MetaText, "(c) 1998")))
	if len(k.Lyrics) != 0 || len(k.Melody) != 0 || len(k.Tracks) != 1 || k.Title != "From the file" {
		t.Errorf("instrumental: lyrics %q, %d sung notes, %d tracks, title %q", lyricTexts(k), len(k.Melody), len(k.Tracks), k.Title)
	}
}

func TestKarEncodings(t *testing.T) {
	for name, text := range map[string]string{"UTF-8": "coração", "Windows-1252": "cora\xE7\xE3o"} {
		if got := lyricTexts(parseMidi(t, words(smf.MetaText, text, " meu"), line("Piano", 0, 60))); got != "coração |meu|" {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestKarNotes(t *testing.T) {
	k := parseMidi(t, slices.Concat(
		[]smf.Event{
			smftest.Channel(0, smf.NoteOn, 0, 60, 80), smftest.Channel(quarter, smf.NoteOn, 0, 60, 80), // without releasing first
			smftest.Channel(2*quarter, smf.NoteOn, 0, 60, 0),
			smftest.Channel(2*quarter, smf.NoteOn, 0, 64, 80), smftest.Channel(3*quarter, smf.Controller, 0, 123, 0),
			smftest.Channel(3*quarter, smf.NoteOn, 0, 67, 80), // never releases
		},
		smftest.Note(3*quarter, quarter, 9, 38), smftest.Note(0, 0, 9, 42),
	))
	if got := describeNotes(k.Tracks[0].Notes); got != "C4 0-500, C4 500-1000, E4 1000-1500, G4 1500-2000" {
		t.Errorf("notes: %s", got)
	}
	drums := k.Tracks[1]
	if !drums.Drums || len(drums.Notes) != 2 || drums.Notes[0].Key != 42 || drums.Notes[0].DurationMS != 1 {
		t.Errorf("percussion: %+v", drums)
	}
}

func TestKarInstrumentsAndControls(t *testing.T) {
	k := parseMidi(t,
		// The setup usually comes in another track; it applies to the channel.
		[]smf.Event{
			smftest.Channel(0, smf.ProgramChange, 2, 24), smftest.Channel(0, smf.Controller, 2, 7, 90), smftest.Channel(0, smf.Controller, 5, 7, 10),
			smftest.Channel(0, smf.Controller, 2, 101, 0), smftest.Channel(0, smf.Controller, 2, 100, 0), smftest.Channel(0, smf.Controller, 2, 6, 12),
			smftest.Channel(quarter, smf.PitchBend, 2, 0, 0x60), smftest.Channel(2*quarter, smf.ProgramChange, 2, 40),
		},
		line("Violão", 2, 60, 62, 64))
	if len(k.Tracks) != 1 || k.Tracks[0].Program != 25 {
		t.Fatalf("tracks: %+v", k.Tracks)
	}
	expect(t, "controls", k.Tracks[0].Controls, []model.Control{
		{Kind: model.Volume, Value: 90}, {Kind: model.BendRange, Value: 12},
		{StartMS: 500, Kind: model.PitchBend, Value: 4096}, {StartMS: 1000, Kind: model.ProgramChange, Value: 41},
	})
}

func TestKarLateInstrument(t *testing.T) {
	for name, tc := range map[string]struct {
		events []smf.Event
		want   int
		later  int // instrument changes left during the song
	}{
		"right after the first note": {[]smf.Event{smftest.Channel(quarter/4, smf.ProgramChange, 2, 29)}, 30, 0},
		"in the middle of the song":  {[]smf.Event{smftest.Channel(3*quarter, smf.ProgramChange, 2, 29)}, 1, 1},
		"already set up before":      {[]smf.Event{smftest.Channel(0, smf.ProgramChange, 2, 24), smftest.Channel(quarter/4, smf.ProgramChange, 2, 29)}, 25, 1},
	} {
		tr := parseMidi(t, tc.events, line("Guitarra", 2, 60, 62, 64, 65, 67)).Tracks[0]
		if tr.Program != tc.want || len(tr.Controls) != tc.later {
			t.Errorf("%s: instrument %d with %d changes, want %d with %d", name, tr.Program, len(tr.Controls), tc.want, tc.later)
		}
	}
}

func TestKarTitles(t *testing.T) {
	for _, tc := range []struct {
		file          string
		tags          []string
		title, artist string
	}{
		{"x", []string{"Canção", "Cantora"}, "Canção", "Cantora"},
		{"x", []string{"Canção - Cantora"}, "Canção", "Cantora"},
		{"x", []string{"Canção by Cantora", "Words & Music by Fulano"}, "Canção", "Cantora"},
		{"x", []string{"Canção", "Words by Fulano", "by Cantora"}, "Canção", "Cantora"},
		{"x", []string{"Bem-te-vi - Ao vivo", "Cantora"}, "Bem-te-vi - Ao vivo", "Cantora"},
		{"x", []string{"*****", "Canção (4 e 8)"}, "Canção", ""},
		{"x", []string{"Canção - Cantora (KAR by: alguém)", "kar by Beltrano"}, "Canção", "Cantora"},
		{"x", []string{"Music - Cantora"}, "Music", "Cantora"},
		// The file name decides the order and fills in what is missing.
		{"___Cantora_-_Outra_Cancao_-_1", []string{">>> CANTORA - OUTRA CANÇÃO (1977) <<<", "*** Estúdio Productions ***"}, "OUTRA CANÇÃO (1977)", "CANTORA"},
		{"Cantora - Cancao", []string{"Canção"}, "Canção", "Cantora"},
		{"Cantora_-_Cancao", []string{"CANCAO", "CANTORA"}, "Cancao", "Cantora"},
		{"Cantora - Cancao", []string{"Cancao - Cantora"}, "Cancao", "Cantora"},
		{"Cantora - Cancao", []string{"CANCAO~1"}, "Cancao", "Cantora"},
		{"Cantora - Cancao", nil, "Cancao", "Cantora"},
		{"Cantora - Cancao", []string{"Cantora", "Canção"}, "Canção", "Cantora"},
		{"Outro - Nome", []string{"Canção", "Cantora"}, "Canção", "Cantora"},
		{"my_song", nil, "my song", ""},
		// Credit words also appear in titles.
		{"Cantora - Words", []string{"Words", "Cantora"}, "Words", "Cantora"},
		{"Cantora - Email My Heart", nil, "Email My Heart", "Cantora"},
		{"x", []string{"Low Man's Lyric", "Cantora"}, "Low Man's Lyric", "Cantora"},
	} {
		var tags []smf.Event
		for _, tag := range tc.tags {
			tags = append(tags, smftest.Meta(0, smf.MetaText, "@T"+tag))
		}
		k, err := parseKarBytes(midiFile(tags, line("Piano", 0, 60)), "folder/"+tc.file+".kar")
		if err != nil || k.Title != tc.title || k.Artist != tc.artist {
			t.Errorf("%s %q: %q by %q (%v)", tc.file, tc.tags, k.Title, k.Artist, err)
		}
	}
}

// In a duet each singer has their own track, and the scored melody needs both.
func TestKarDuet(t *testing.T) {
	texts := make([]string, 24)
	her, him := make([]int, 24), make([]int, 24)
	for i := range texts {
		texts[i] = "la "
		if i < 14 {
			her[i] = 72
		}
		if i >= 12 { // two syllables are sung together
			him[i] = 60
		}
	}
	k := parseMidi(t, words(smf.MetaText, texts...), line("Lead (female)", 0, her...), line("Lead (male)", 1, him...), line("Baixo", 2, 40))
	if len(k.Melody) != 24 || k.Melody[13].Key != 72 || k.Melody[14].Key != 60 {
		t.Errorf("melody: %s", melodyLine(k))
	}
	for i, n := range k.Melody {
		if n.Syllable != i {
			t.Errorf("note %d sings syllable %d", i, n.Syllable)
		}
	}
	if got := describeNotes(k.Tracks[1].Notes); got != "C4 6000-6500, C4 6500-7000" {
		t.Errorf("the second voice of the part sung together should accompany: %s", got)
	}
}

func TestKarPrefersLyricsWithBreaks(t *testing.T) {
	texts := []string{"um ", "dois ", "três ", "quatro ", "cinco "}
	k := parseMidi(t, words(smf.MetaLyric, texts...), words(smf.MetaText, "um ", "dois ", "/três ", "quatro ", "cinco "), line("Piano", 0, 60))
	if got := lyricTexts(k); got != "um |dois |/três |quatro |cinco |" {
		t.Errorf("lyrics: %s", got)
	}
}

// The melody track also plays the introduction and an answer between the verses.
func TestKarInstrumentalPhrasesAreNotSung(t *testing.T) {
	voice := line("Voz", 0, 72, 74, 0, 0, 60, 62, 64, 0, 0, 76, 77, 0, 65, 67)
	k := parseMidi(t, words(smf.MetaText, "", "", "", "", "um ", "dois", "", "", "", "", "", "", " três ", "fim"), voice)
	if m, a := melodyLine(k), describeNotes(accompaniment(k)); m != "C4 2000-2500, D4 2500-3000, E4 3000-3500, F4 6000-6500, G4 6500-7000" ||
		a != "C5 0-500, D5 500-1000, E5 4500-5000, F5 5000-5500" {
		t.Errorf("sung: %s\nplayed: %s", m, a)
	}
}

func TestFindMelody(t *testing.T) {
	texts := strings.Fields("\\um dois três qua tro cin co seis se te oi to")
	for i := range texts {
		texts[i] += " "
	}
	sung := []int{60, 62, 64, 65, 67, 65, 64, 62, 60, 62, 64, 60}
	melisma := append(line("", 3, sung...), smftest.Note(12*quarter, quarter, 3, 62)...)
	harmony := make([]int, len(sung)) // second voice, which sings only part of the lyrics
	for i, key := range sung {
		if i%3 > 0 {
			harmony[i] = key - 4
		}
	}
	var arpeggio, hihat []smf.Event
	for i := range int64(4 * len(sung)) {
		arpeggio = append(arpeggio, smftest.Note(i*quarter/4, quarter/4, 5, 55+int(i%4)*4)...)
		hihat = append(hihat, smftest.Note(i*quarter/2, 10, 9, 42)...)
	}
	chords := slices.Concat(line("", 6, sung...), line("", 6, 48, 48, 48, 48, 48, 48, 48, 48, 48, 48, 48, 48), line("", 6, 52, 52, 52, 52, 52, 52, 52, 52, 52, 52, 52, 52))
	bass := line("Baixo", 1, 36, 0, 0, 0, 41, 0, 0, 0, 36, 0, 0, 0)

	for name, tc := range map[string]struct {
		tracks [][]smf.Event
		want   string // first notes, or "" if no track will do
	}{
		"among bass, arpeggio and drums":        {[][]smf.Event{bass, arpeggio, hihat, melisma}, "C4 0-500, D4 500-1000"},
		"with a second voice":                   {[][]smf.Event{line("", 4, harmony...), melisma}, "C4 0-500, D4 500-1000"},
		"solo instead of chords":                {[][]smf.Event{chords, melisma}, "C4 0-500, D4 500-1000"},
		"the name decides between equals":       {[][]smf.Event{line("Flauta", 4, 72, 74, 76, 77, 79, 77, 76, 74, 72, 74, 76, 72), line("Melodia", 3, sung...)}, "C4 0-500, D4 500-1000"},
		"none follows the lyrics":               {[][]smf.Event{bass, arpeggio, hihat}, ""},
		"second voice with a name":              {[][]smf.Event{line("Vocal harmony", 4, 72, 74, 76, 77, 79, 77, 76, 74, 72, 74, 76, 72), line("Vocal", 3, sung...)}, "C4 0-500, D4 500-1000"},
		"suggestive name but it does not match": {[][]smf.Event{line("Vocal", 1, 60, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 60)}, ""},
	} {
		k := parseMidi(t, append([][]smf.Event{words(smf.MetaText, texts...)}, tc.tracks...)...)
		if got := melodyLine(k); !strings.HasPrefix(got, tc.want) || (tc.want == "") != (got == "") {
			t.Errorf("%s: %.60s", name, got)
		}
		if len(k.Lyrics) != 12 {
			t.Errorf("%s: %d syllables", name, len(k.Lyrics))
		}
	}
}

// Whoever sequences by hand does not hit the same tick for the lyrics and the note, and a syllable
// can have several notes.
func TestSyllablesFollowLooseNotes(t *testing.T) {
	ms := func(v int64) int64 { return v * quarter / 500 }
	var voice []smf.Event
	for _, n := range [][3]int64{{50, 400, 60}, {450, 300, 62}, {775, 200, 64}, {1600, 300, 65}, {2050, 200, 67}} {
		voice = append(voice, smftest.Note(ms(n[0]), ms(n[1]), 0, int(n[2]))...)
	}
	k := parseMidi(t, words(smf.MetaText, "um ", "dois ", "", "três ", "fim"), voice)
	expect(t, "lyrics", k.Lyrics, []model.Syllable{
		{DurationMS: 450, Text: "um "}, {StartMS: 500, DurationMS: 475, Text: "dois "},
		{StartMS: 1500, DurationMS: 400, Text: "três "}, {StartMS: 2000, DurationMS: 250, Text: "fim"},
	})
	var syllables []int
	for _, n := range k.Melody {
		syllables = append(syllables, n.Syllable)
	}
	expect(t, "syllables of the notes", syllables, []int{0, 1, -1, 2, 3})
}

func TestMelodyChordKeepsTopNote(t *testing.T) {
	low, high := line("Voz", 0, 60, 62, 64), line("", 0, 64, 65, 67)
	k := parseMidi(t, words(smf.MetaText, "um ", "dois ", "três"), slices.Concat(low, high))
	if m, a := melodyLine(k), describeNotes(accompaniment(k)); m != "E4 0-500, F4 500-1000, G4 1000-1500" || a != "C4 0-500, D4 500-1000, E4 1000-1500" {
		t.Errorf("melody %s; accompaniment %s", m, a)
	}
}

func TestKarRejectsUselessFiles(t *testing.T) {
	for name, data := range map[string][]byte{
		"not MIDI": []byte("text"),
		"no notes": midiFile([]smf.Event{smftest.Tempo(0, 100)}),
		"too long": midiFile(smftest.Note(0, 0x0FFFFFFF, 0, 60)),
	} {
		if k, err := parseKarBytes(data, "x"); err == nil {
			t.Errorf("%s: accepted with %d ms", name, k.DurationMS)
		}
	}
}

func FuzzParseKar(f *testing.F) {
	f.Add(midiFile(words(smf.MetaText, "\\um ", "dois ", "/três"), line("Voz", 0, 60, 62, 64), line("", 9, 38, 42)))
	f.Add(midiFile(words(smf.MetaLyric, "A-", "mor\r", "meu"), []smf.Event{smftest.Tempo(0, 90), smftest.Channel(3, smf.PitchBend, 1, 3, 9)}, line("Baixo", 1, 40)))
	f.Fuzz(func(t *testing.T, data []byte) {
		k, err := parseKarBytes(data, "x")
		if err != nil {
			return
		}
		if err := k.Validate(); err != nil {
			t.Fatal(err)
		}
	})
}
