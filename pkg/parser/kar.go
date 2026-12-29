package parser

import (
	"cmp"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"pioke/pkg/i18n"
	"pioke/pkg/model"
	"pioke/pkg/smf"
)

const (
	midiDrumChannel = 9 // channel 10, counting from 0
	// maxKarMS rejects files with absurd times, which would run out of memory when generating the
	// sound.
	maxKarMS = 60 * 60 * 1000
	// maxLoneSyllableMS limits how long a syllable without a note stays lit, so that it does not go
	// across an instrumental part.
	maxLoneSyllableMS = 3000
	// minTextEvents is how many moments with text a file without karaoke marks must have for the
	// texts to count as lyrics: a few are just credits and comments.
	minTextEvents = 10
	// lateSetupMS is until when, after the first note, the choice of instrument still counts as
	// initial setup.
	lateSetupMS = 1000
)

// ParseKar reads a .kar or .mid file: a MIDI file, with the lyrics in text events, and translates
// it into model.Karaoke. The sung melody is chosen by findMelody; if no track is convincing, the
// song plays and shows the lyrics, but Melody is left empty.
func ParseKar(filePath string) (*model.Karaoke, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, i18n.Errorf("error reading the MIDI file: %w", err)
	}
	k, err := parseKarBytes(data, filePath)
	if err != nil {
		return nil, i18n.Errorf("error reading %s: %w", filePath, err)
	}
	return k, nil
}

// ParseKarHeader reads only what appears in the song list: title, artist, key, tempo and lyrics. It
// does not build the notes, the slow part.
func ParseKarHeader(filePath string) (*model.Karaoke, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, i18n.Errorf("error reading the MIDI file: %w", err)
	}
	f, err := smf.ParseMeta(data)
	if err != nil {
		return nil, i18n.Errorf("error reading %s: %w", filePath, err)
	}
	k, _ := readKarHeader(f, filePath)
	return k, nil
}

// karSource is the file already read, for the part of the translation that deals with the notes.
type karSource struct {
	file   *smf.File
	clock  midiClock
	decode func([]byte) string

	unusable bool // most of the events have impossible times
}

func readKarHeader(f *smf.File, path string) (*model.Karaoke, karSource) {
	clock := newMidiClock(f)
	unusable := dropAbsurdTimes(f, clock)
	k := &model.Karaoke{Tempos: slices.DeleteFunc(clock.tempos(), func(t model.Tempo) bool { return t.StartMS > maxKarMS })}
	texts := readKarTexts(f, clock)
	k.Title, k.Artist = chooseTitle(texts.title, texts.artist, path)
	k.Lyrics = texts.lyrics
	readSignatures(k, f)
	return k, karSource{f, clock, texts.decode, unusable}
}

// dropAbsurdTimes discards the events with an impossible time, from a defect in the file, and tells
// whether they are the majority.
func dropAbsurdTimes(f *smf.File, clock midiClock) bool {
	total, dropped := 0, 0
	for i := range f.Tracks {
		events := f.Tracks[i].Events
		keep := len(events)
		for keep > 0 && clock.ms(events[keep-1].Tick) > maxKarMS {
			if keep--; events[keep].Meta != smf.MetaEnd {
				dropped++
			}
		}
		for _, e := range events {
			if e.Meta != smf.MetaEnd {
				total++
			}
		}
		f.Tracks[i].Events = events[:keep]
	}
	return dropped*2 >= total && dropped > 0
}

func parseKarBytes(data []byte, path string) (*model.Karaoke, error) {
	f, err := smf.Parse(data)
	if err != nil {
		return nil, err
	}
	k, src := readKarHeader(f, path)
	if src.unusable {
		return nil, i18n.Error("the song is too long: the times in the file must be wrong")
	}
	tracks := readMidiTracks(src.file, src.clock, src.decode)
	extractMelody(k, tracks)
	for _, t := range tracks {
		if len(t.Notes) > 0 {
			k.Tracks = append(k.Tracks, t.Track)
		}
	}
	setLyricDurations(k)
	tidy(k)
	if k.DurationMS == 0 {
		return nil, i18n.Error("MIDI file without any notes or lyrics")
	}
	return k, nil
}

// midiClock converts ticks to ms, following the tempo changes of every track.
type midiClock struct {
	marks []clockMark
}

type clockMark struct {
	tick      int64
	ms        float64
	msPerTick float64
	bpm       float64 // 0 in SMPTE files, which have no tempo
}

func newMidiClock(f *smf.File) midiClock {
	d := f.Division
	if d.FramesPerSecond > 0 {
		return midiClock{[]clockMark{{msPerTick: 1000 / (d.FramesPerSecond * float64(d.TicksPerFrame))}}}
	}
	at := func(tick int64, bpm float64) clockMark {
		return clockMark{tick: tick, msPerTick: 60000 / bpm / float64(d.TicksPerQuarter), bpm: bpm}
	}
	marks := []clockMark{at(0, defaultTempo)}
	for _, t := range f.Tracks {
		for _, e := range t.Events {
			if e.Meta != smf.MetaTempo || len(e.Payload) < 3 {
				continue
			}
			if us := int(e.Payload[0])<<16 | int(e.Payload[1])<<8 | int(e.Payload[2]); us > 0 {
				marks = append(marks, at(e.Tick, 60e6/float64(us)))
			}
		}
	}
	slices.SortStableFunc(marks, func(a, b clockMark) int { return cmp.Compare(a.tick, b.tick) })
	for i := 1; i < len(marks); i++ {
		previous := marks[i-1]
		marks[i].ms = previous.ms + float64(marks[i].tick-previous.tick)*previous.msPerTick
	}
	return midiClock{marks}
}

func (c midiClock) ms(tick int64) int64 {
	i, _ := slices.BinarySearchFunc(c.marks, tick+1, func(m clockMark, t int64) int { return cmp.Compare(m.tick, t) })
	// Among marks at the same tick the last one is valid, which is the one before the first after
	// tick.
	m := c.marks[max(i-1, 0)]
	return int64(math.Round(m.ms + float64(tick-m.tick)*m.msPerTick))
}

func (c midiClock) tempos() []model.Tempo {
	var out []model.Tempo
	for i, m := range c.marks {
		if m.bpm == 0 || i+1 < len(c.marks) && c.marks[i+1].tick == m.tick {
			continue
		}
		if n := len(out); n > 0 && out[n-1].BPM == m.bpm {
			continue
		}
		out = append(out, model.Tempo{StartMS: int64(math.Round(m.ms)), BPM: m.bpm})
	}
	return out
}

func readSignatures(k *model.Karaoke, f *smf.File) {
	for _, t := range f.Tracks {
		for _, e := range t.Events {
			switch {
			case e.Meta == smf.MetaTimeSig && len(e.Payload) >= 2 && k.TimeSig == "" && e.Payload[0] > 0 && e.Payload[1] < 8:
				k.TimeSig = fmt.Sprintf("%d/%d", e.Payload[0], 1<<e.Payload[1])
			case e.Meta == smf.MetaKeySig && len(e.Payload) >= 2 && k.Key == "":
				mode := ""
				if e.Payload[1] == 1 {
					mode = "minor"
				}
				k.Key = fifthsToKeyName(int(int8(e.Payload[0])), mode)
			}
		}
	}
}

// karTexts is what the file brings as text.
type karTexts struct {
	title, artist string
	lyrics        []model.Syllable // without a duration yet
	decode        func([]byte) string
}

type karText struct {
	tick int64
	text string
}

// readKarTexts separates the lyrics from the song data. The lyrics can be in text events (.kar) or
// lyric events (.mid), sometimes in both or in several tracks: the sequence with the most syllables
// is used, so that nothing appears twice.
func readKarTexts(f *smf.File, clock midiClock) karTexts {
	out := karTexts{decode: textDecoder(f)}
	isKar := false
	var best []karText
	for _, kind := range []byte{smf.MetaLyric, smf.MetaText} {
		for _, t := range f.Tracks {
			var texts []karText
			ticks := map[int64]bool{}
			for _, e := range t.Events {
				if e.Status != smf.MetaEvent || e.Meta != kind {
					continue
				}
				text := out.decode(e.Payload)
				if strings.HasPrefix(text, "@") {
					isKar = true
					if value, ok := strings.CutPrefix(text, "@T"); ok {
						value = cleanTitle(value)
						switch {
						case creditRe.MatchString(value) || value == "":
						case out.title == "":
							out.title = value
						case out.artist == "":
							out.artist = value
						}
					}
					continue
				}
				texts = append(texts, karText{e.Tick, text})
				if strings.TrimSpace(text) != "" {
					ticks[e.Tick] = true
				}
			}
			if kind == smf.MetaText && !isKar && len(ticks) < minTextEvents {
				continue
			}
			// When they are almost the same size, the one with line breaks is used.
			if len(texts) > len(best) && (hasBreaks(texts) || !hasBreaks(best) || len(texts)*4 > len(best)*5) ||
				len(texts)*5 > len(best)*4 && hasBreaks(texts) && !hasBreaks(best) {
				best = texts
			}
		}
	}
	out.lyrics = joinSyllables(best, clock)
	return out
}

// textDecoder picks the encoding of the texts, which the file does not tell: UTF-8 if they are all
// valid, otherwise Windows-1252, the most common in old files.
func textDecoder(f *smf.File) func([]byte) string {
	decode := func(b []byte) string { return string(b) }
	for _, t := range f.Tracks {
		for _, e := range t.Events {
			isText := e.Status == smf.MetaEvent && e.Meta >= smf.MetaText && e.Meta <= smf.MetaLyric
			if isText && !utf8.Valid(e.Payload) {
				decode = func(b []byte) string {
					s, err := charmap.Windows1252.NewDecoder().Bytes(b)
					if err != nil {
						return ""
					}
					return string(s)
				}
			}
		}
	}
	return func(b []byte) string {
		return strings.Map(func(r rune) rune {
			if r == '\u00a0' {
				return ' '
			}
			if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' || r == utf8.RuneError {
				return -1
			}
			return r
		}, decode(b))
	}
}

func hasBreaks(texts []karText) bool {
	return slices.ContainsFunc(texts, func(t karText) bool {
		return strings.ContainsAny(t.text, "\r\n") || strings.HasPrefix(t.text, "/") || strings.HasPrefix(t.text, "\\")
	})
}

// cleanSyllable removes the singing marks some authors put in the lyrics: "~" prolongs the
// syllable, "que_é" are two words sung together, and a ">" by itself marks an entry.
func cleanSyllable(text string) string {
	core := strings.TrimSpace(text)
	if core != "" && strings.Trim(core, "~<>_") == "" {
		return strings.Repeat(" ", min(len(text)-len(core), 1))
	}
	text = strings.ReplaceAll(text, "~", "")
	// A "_" or "\" between letters separates words.
	runes := []rune(text)
	for i := 1; i+1 < len(runes); i++ {
		if (runes[i] == '_' || runes[i] == '\\') && unicode.IsLetter(runes[i-1]) && unicode.IsLetter(runes[i+1]) {
			runes[i] = ' '
		}
	}
	return string(runes)
}

// joinSyllables converts the texts into syllables. In a .kar, "\" starts a screen and "/" a line,
// and the space between words may come at the start of the next syllable; in lyric events the line
// ends with CR or LF. In model.Karaoke the break is on the syllable that starts the line and the
// space at the end of the word.
func joinSyllables(texts []karText, clock midiClock) []model.Syllable {
	var out []model.Syllable
	pending := model.NoBreak
	endWord := func() {
		if n := len(out); n > 0 && !strings.HasSuffix(out[n-1].Text, " ") {
			out[n-1].Text += " "
		}
	}
	add := func(tick int64, text string) {
		if strings.TrimSpace(text) == "" {
			if text != "" {
				endWord()
			}
			return
		}
		trimmed := strings.TrimLeft(text, " ")
		if trimmed != text || pending != model.NoBreak {
			endWord()
		}
		if s := strings.TrimRight(trimmed, " "); s != trimmed {
			trimmed = s + " "
		}
		s := model.Syllable{StartMS: clock.ms(tick), Text: trimmed}
		if len(out) > 0 {
			s.Break = pending
		}
		pending = model.NoBreak
		out = append(out, s)
	}
	spaced := false // there are spaces separating the words
	phrases := 0    // texts with more than one word
	for _, t := range texts {
		text := cleanSyllable(strings.ReplaceAll(t.text, "\t", " "))
		if marked := strings.TrimLeft(text, " "); strings.HasPrefix(marked, "/") || strings.HasPrefix(marked, "\\") {
			text = marked
		}
		core := strings.Trim(text, "\r\n/\\")
		spaced = spaced || strings.Contains(core, " ")
		if strings.Contains(strings.TrimSpace(core), " ") {
			phrases++
		}
		for len(text) > 0 && (text[0] == '/' || text[0] == '\\') {
			if pending = max(pending, model.LineBreak); text[0] == '\\' {
				pending = model.PageBreak
			}
			text = text[1:]
		}
		for {
			i := strings.IndexAny(text, "\r\n")
			if i < 0 {
				break
			}
			add(t.tick, text[:i])
			pending = max(pending, model.LineBreak)
			text = text[i+1:]
		}
		add(t.tick, text)
	}
	broken := slices.ContainsFunc(out, func(s model.Syllable) bool { return s.Break != model.NoBreak })
	switch {
	case !spaced:
		splitWordsByHyphen(out)
	case !broken && phrases > len(out)/2: // each text is a whole line
		for i := range out {
			out[i].Text = strings.TrimRight(out[i].Text, " ") + " "
			if i > 0 {
				out[i].Break = model.LineBreak
			}
		}
	}
	return out
}

// splitWordsByHyphen separates the words of files that do not use spaces: in them, the hyphen at
// the end of a syllable says that the word goes on.
func splitWordsByHyphen(syllables []model.Syllable) {
	if len(syllables) < 2 {
		return
	}
	for i := range syllables {
		s := &syllables[i]
		text := strings.TrimRight(s.Text, " ")
		if joined := strings.TrimRight(text, "-_"); joined != text && joined != "" {
			s.Text = joined
		} else {
			s.Text = text + " "
		}
	}
}

// midiTrack is an accompaniment track with the channel it came from.
type midiTrack struct {
	model.Track
	channel int
}

// controlKinds are the controls that are passed on to the sound, by MIDI number.
var controlKinds = map[byte]model.ControlKind{7: model.Volume, 10: model.Pan, 11: model.Expression, 64: model.Sustain}

// readMidiTracks separates the notes by track and channel. Instrument and controls apply to the
// whole channel, even when they are in another track of the file.
func readMidiTracks(f *smf.File, clock midiClock, decode func([]byte) string) []midiTrack {
	type trackEvent struct {
		smf.Event
		track int
	}
	var events []trackEvent
	names := make([]string, len(f.Tracks))
	for i, t := range f.Tracks {
		for _, e := range t.Events {
			if e.Status == smf.MetaEvent {
				if e.Meta == smf.MetaTrackName && names[i] == "" {
					names[i] = collapseWhitespace(decode(e.Payload))
				}
				continue
			}
			events = append(events, trackEvent{e, i})
		}
	}
	// At the same moment: release, set up and only then play, whatever the track.
	order := func(e smf.Event) int {
		switch {
		case e.Status == smf.NoteOff || e.Status == smf.NoteOn && e.Data[1] == 0:
			return 0
		case e.Status == smf.NoteOn:
			return 2
		}
		return 1
	}
	slices.SortStableFunc(events, func(a, b trackEvent) int {
		return cmp.Or(cmp.Compare(a.Tick, b.Tick), cmp.Compare(order(a.Event), order(b.Event)))
	})

	type source struct{ track, channel int }
	type voice struct {
		source
		key byte
	}
	var (
		tracks   []midiTrack
		index    = map[source]int{}
		sounding = map[voice]int{} // index of the note in tracks[...].Notes
		controls [16][]model.Control
		rpn      = [16][2]byte{}
	)
	for i := range rpn {
		rpn[i] = [2]byte{0x7F, 0x7F}
	}
	release := func(v voice, ms int64) {
		if n, ok := sounding[v]; ok {
			note := &tracks[index[v.source]].Notes[n]
			note.DurationMS = max(ms-note.StartMS, 1)
			delete(sounding, v)
		}
	}
	// letGo releases a key. If it was not sounding, the note may start and end at this same tick,
	// common in percussion: the sorting puts the end before the start.
	instant := map[voice]int64{}
	letGo := func(v voice, tick, ms int64) {
		if _, ok := sounding[v]; !ok {
			instant[v] = tick
		}
		release(v, ms)
	}
	releaseChannel := func(channel int, ms int64) {
		for v := range sounding {
			if v.channel == channel {
				release(v, ms)
			}
		}
	}

	end := int64(0)
	for _, e := range events {
		ms := clock.ms(e.Tick)
		end = max(end, ms)
		ch := e.Channel
		src := source{e.track, ch}
		control := func(kind model.ControlKind, value int) {
			controls[ch] = append(controls[ch], model.Control{StartMS: ms, Kind: kind, Value: value})
		}
		switch e.Status {
		case smf.NoteOff:
			letGo(voice{src, e.Data[0]}, e.Tick, ms)
		case smf.NoteOn:
			v := voice{src, e.Data[0]}
			if e.Data[1] == 0 {
				letGo(v, e.Tick, ms)
				continue
			}
			release(v, ms) // the same key again releases the previous one
			i, ok := index[src]
			if !ok {
				i = len(tracks)
				index[src] = i
				t := midiTrack{channel: ch}
				t.Name = names[e.track]
				t.Drums = ch == midiDrumChannel
				tracks = append(tracks, t)
			}
			sounding[v] = len(tracks[i].Notes)
			tracks[i].Notes = append(tracks[i].Notes, model.Note{StartMS: ms, Key: int(e.Data[0]), Velocity: int(e.Data[1]), Syllable: -1})
			if at, ok := instant[v]; ok && at == e.Tick {
				release(v, ms)
			}
		case smf.ProgramChange:
			control(model.ProgramChange, int(e.Data[0])+1)
		case smf.PitchBend:
			control(model.PitchBend, int(e.Data[0])|int(e.Data[1])<<7-8192)
		case smf.Controller:
			switch number, value := e.Data[0], int(e.Data[1]); number {
			case 101:
				rpn[ch][0] = e.Data[1]
			case 100:
				rpn[ch][1] = e.Data[1]
			case 6:
				if rpn[ch] == [2]byte{0, 0} {
					control(model.BendRange, value)
				}
			case 120, 123:
				releaseChannel(ch, ms)
			case 121:
				control(model.Expression, 127)
				control(model.Sustain, 0)
				control(model.PitchBend, 0)
			default:
				if kind, ok := controlKinds[number]; ok {
					control(kind, value)
				}
			}
		}
	}
	for v := range sounding {
		release(v, end)
	}
	for i := range tracks {
		t := &tracks[i]
		if !t.Drums {
			t.Program = startProgram(controls[t.channel], t.Notes[0].StartMS)
		}
		t.Controls = trackControls(controls[t.channel], *t)
	}
	return tracks
}

// startProgram returns the instrument of a track that starts at firstMS: the one the channel
// already had or, without any, the first that comes right after. Some files only set up the channel
// with the first chord already sounding, and it would come out as a piano.
func startProgram(controls []model.Control, firstMS int64) int {
	program := 0
	for _, c := range controls {
		if c.Kind != model.ProgramChange {
			continue
		}
		if c.StartMS <= firstMS || program == 0 && c.StartMS <= firstMS+lateSetupMS {
			program = c.Value
		}
	}
	return max(program, 1)
}

// trackControls picks, among the channel's controls, those that affect the track: instrument
// changes before the first note are already in Track.Program, and percussion does not change
// instrument.
func trackControls(all []model.Control, t midiTrack) []model.Control {
	first, last := t.Notes[0].StartMS, t.Notes[len(t.Notes)-1].StartMS+t.Notes[len(t.Notes)-1].DurationMS
	var out []model.Control
	program := t.Program
	for _, c := range all {
		if c.StartMS > last {
			break
		}
		if c.Kind == model.ProgramChange {
			if t.Drums || c.StartMS <= first || c.Value == program {
				continue
			}
			program = c.Value
		}
		out = append(out, c)
	}
	return out
}
