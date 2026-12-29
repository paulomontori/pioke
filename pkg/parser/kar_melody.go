package parser

import (
	"cmp"
	"math"
	"regexp"
	"slices"

	"pioke/pkg/model"
)

const (
	// syncToleranceMS is the distance up to which a note and a syllable count as together.
	syncToleranceMS = 120
	// chordSpreadMS is the distance between notes of the same chord played by hand.
	chordSpreadMS = 15
	// extendNoteMS is the longest gap between notes that still count as the same syllable.
	extendNoteMS = 400

	// Minimums for a track to be the melody. Below them the song is not scored: rating the singing
	// against the wrong track would be worse.
	minMelodyCoverage       = 0.6
	minNamedMelodyCoverage  = 0.4
	minMelodyPrecision      = 0.55
	minNamedMelodyPrecision = 0.3
	minDuetCoverage         = 0.45
	clearPrecision          = 0.75
	minMelodyScore          = 0.6

	// interludeMS is the distance from the lyrics beyond which a note does not count in precision:
	// the melody track sometimes plays the solos too.
	interludeMS = 1500
)

var secondVoiceNameRe = regexp.MustCompile(`(?i)\b(harmony|harmonies|harm|back\w*|bkg|bgv|second|segunda|2nd|chorus|choir|coro|duet)\b`)

var (
	melodyTrackNameRe = regexp.MustCompile(`(?i)\b(mel|melod\w*|voc\w*|voic\w*|vox|voz|vozes|lead vo\w*|canto|cantor\w*|singer|sing)\b`)
	// padNameRe are keyboard sounds that imitate a voice, not someone singing.
	padNameRe = regexp.MustCompile(`(?i)\b(pad|syn\w*|space|strings|aahs?|oohs?|doos?)\b`)
)

// melodyFit measures how well a track follows the lyrics. coverage is the share of the syllables
// with a note starting along with them, precision the share of the notes near the lyrics that have
// a syllable, and solo the share of the moments with a single note. The first two complete each
// other: a hi-hat follows every syllable but has too many notes, and a bass has few notes but does
// not follow the lyrics.
type melodyFit struct {
	coverage, precision, solo float64
	named, vocalRange         bool
	second                    bool // the name says it is the second voice or a choir
	bass                      bool // bass instrument
}

func (f melodyFit) score() float64 {
	s := 0.45*f.coverage + 0.3*f.precision + 0.15*f.solo
	if f.named {
		s += 0.1
	}
	if f.vocalRange {
		s += 0.05
	}
	if f.second {
		s -= 0.1 // enough for the main one to win when both sing the same lyrics
	}
	return s
}

func (f melodyFit) convincing() bool {
	coverage, precision := minMelodyCoverage, minMelodyPrecision
	switch {
	case f.named:
		coverage, precision = minNamedMelodyCoverage, minNamedMelodyPrecision
	case f.precision >= 0.9 && f.solo >= 0.9 && !f.bass:
		coverage = minDuetCoverage // only plays along with the lyrics: one of the singers of a duet
	}
	// A chord backing or a busy bass also hits many syllables, but with notes to spare.
	if !f.named && f.precision < clearPrecision && (f.solo < 0.85 || f.bass) {
		return false
	}
	return f.coverage >= coverage && f.precision >= precision && f.score() >= minMelodyScore
}

// findMelody returns the index of the sung track, or -1 if none is convincing. The file does not
// say which one it is.
func findMelody(tracks []midiTrack, lyrics []model.Syllable) int {
	sung := distinctStarts(lyrics, func(s model.Syllable) int64 { return s.StartMS }, 0)
	if len(sung) == 0 {
		return -1
	}
	best, bestScore := -1, 0.0
	for i, t := range tracks {
		if t.Drums {
			continue
		}
		if fit := fitMelody(t, sung); fit.convincing() && fit.score() > bestScore {
			best, bestScore = i, fit.score()
		}
	}
	return best
}

func fitMelody(t midiTrack, sung []int64) melodyFit {
	onsets := distinctStarts(t.Notes, func(n model.Note) int64 { return n.StartMS }, chordSpreadMS)
	keys := 0
	for _, n := range t.Notes {
		keys += n.Key
	}
	average := keys / len(t.Notes)

	solo := 0
	for i, from := 0, 0; i < len(onsets); i++ {
		n := 0
		for from+n < len(t.Notes) && (i+1 == len(onsets) || t.Notes[from+n].StartMS < onsets[i+1]) {
			n++
		}
		if n == 1 {
			solo++
		}
		from += n
	}
	pairs := float64(len(pairStarts(sung, onsets)))
	return melodyFit{
		coverage:   pairs / float64(len(sung)),
		precision:  pairs / float64(max(countNear(onsets, sung, interludeMS), 1)),
		solo:       float64(solo) / float64(len(onsets)),
		named:      melodyTrackNameRe.MatchString(t.Name) && !padNameRe.MatchString(t.Name),
		vocalRange: average >= 48 && average <= 79, // C3 to G5
		second:     secondVoiceNameRe.MatchString(t.Name),
		bass:       t.Program >= 33 && t.Program <= 40,
	}
}

// distinctStarts returns the starts in order, joining those within spread ms of the previous one.
func distinctStarts[T any](items []T, start func(T) int64, spread int64) []int64 {
	var out []int64
	for _, item := range items {
		if ms := start(item); len(out) == 0 || ms > out[len(out)-1]+spread {
			out = append(out, ms)
		}
	}
	return out
}

// countNear counts how many moments of a are within distance ms of some moment of b.
func countNear(a, b []int64, distance int64) int {
	n, j := 0, 0
	for _, at := range a {
		for j < len(b) && b[j] < at-distance {
			j++
		}
		if j < len(b) && b[j] <= at+distance {
			n++
		}
	}
	return n
}

// pairStarts matches, in order, each moment of a with the nearest one of b within the tolerance.
// Each moment goes in only one pair. It returns pairs of indexes.
func pairStarts(a, b []int64) [][2]int {
	var pairs [][2]int
	j := 0
	for i, at := range a {
		for j < len(b) && b[j] < at-syncToleranceMS {
			j++
		}
		// Move on while the next note is closer to this syllable than the current one, without
		// taking the note that better matches the next syllable.
		for j+1 < len(b) && abs64(b[j+1]-at) < abs64(b[j]-at) && (i+1 == len(a) || abs64(b[j+1]-at) <= abs64(b[j+1]-a[i+1])) {
			j++
		}
		if j < len(b) && abs64(b[j]-at) <= syncToleranceMS {
			pairs = append(pairs, [2]int{i, j})
			j++
		}
	}
	return pairs
}

// extractMelody picks the sung track and moves it from tracks to k.Melody. In a duet, in which each
// singer has their own track, it adds those of the other voices on the syllables the main one does
// not sing.
func extractMelody(k *model.Karaoke, tracks []midiTrack) {
	main := findMelody(tracks, k.Lyrics)
	if main < 0 {
		return
	}
	k.MelodyProgram = tracks[main].Program
	pending := make([]int, len(k.Lyrics)) // syllables still without a note
	for i := range pending {
		pending[i] = i
	}
	for voice := main; voice >= 0; voice = findOtherVoice(tracks, k.Lyrics, pending) {
		var sung []model.Note
		sung, tracks[voice].Notes = sing(tracks[voice].Notes, k.Lyrics, pending)
		k.Melody = append(k.Melody, sung...)
		done := map[int]bool{}
		for _, n := range sung {
			done[n.Syllable] = true
		}
		left := slices.DeleteFunc(slices.Clone(pending), func(i int) bool { return done[i] })
		if len(left) == len(pending) {
			break
		}
		pending = left
	}
	slices.SortStableFunc(k.Melody, func(a, b model.Note) int { return cmp.Compare(a.StartMS, b.StartMS) })
}

// findOtherVoice looks for another singer's track for the pending syllables, or returns -1. It is
// only valid if it sings most of them and plays almost only along with the lyrics, so that a
// passing instrument does not become a voice.
func findOtherVoice(tracks []midiTrack, lyrics []model.Syllable, pending []int) int {
	const minSyllables, minShare, minCoverage, minPrecision, minSolo = 8, 0.08, 0.5, 0.85, 0.7
	if len(pending) < minSyllables || float64(len(pending)) < minShare*float64(len(lyrics)) {
		return -1
	}
	missing := make([]int64, len(pending))
	for i, s := range pending {
		missing[i] = lyrics[s].StartMS
	}
	missing = slices.Compact(missing)
	all := distinctStarts(lyrics, func(s model.Syllable) int64 { return s.StartMS }, 0)
	best, bestCoverage := -1, minCoverage
	for i, t := range tracks {
		if t.Drums || len(t.Notes) == 0 {
			continue
		}
		fit := fitMelody(t, all)
		if fit.precision < minPrecision || fit.solo < minSolo {
			continue
		}
		onsets := distinctStarts(t.Notes, func(n model.Note) int64 { return n.StartMS }, chordSpreadMS)
		if c := float64(len(pairStarts(missing, onsets))) / float64(len(missing)); c > bestCoverage {
			best, bestCoverage = i, c
		}
	}
	return best
}

// sing separates, from the notes of a track, those that sing the given syllables: one at a time,
// the highest. The other notes of each chord and the phrases without lyrics stay in rest and go
// back as accompaniment.
func sing(notes []model.Note, lyrics []model.Syllable, syllables []int) (sung, rest []model.Note) {
	notes = slices.Clone(notes)
	slices.SortStableFunc(notes, func(a, b model.Note) int { return cmp.Compare(a.StartMS, b.StartMS) })
	var melody []model.Note
	for i := 0; i < len(notes); {
		end := i + 1
		for end < len(notes) && notes[end].StartMS <= notes[i].StartMS+chordSpreadMS {
			end++
		}
		top := i
		for j := i; j < end; j++ {
			if notes[j].Key > notes[top].Key {
				top = j
			}
		}
		for j := i; j < end; j++ {
			if j == top {
				melody = append(melody, notes[j])
			} else {
				rest = append(rest, notes[j])
			}
		}
		i = end
	}

	noteStarts, lyricStarts := make([]int64, len(melody)), make([]int64, len(syllables))
	for i, n := range melody {
		noteStarts[i] = n.StartMS
	}
	for i, s := range syllables {
		lyricStarts[i] = lyrics[s].StartMS
	}
	for _, p := range pairStarts(lyricStarts, noteStarts) {
		melody[p[1]].Syllable = syllables[p[0]]
	}
	sung, instrumental := splitInstrumental(melody, lyrics)
	rest = append(rest, instrumental...)
	slices.SortStableFunc(rest, func(a, b model.Note) int { return cmp.Compare(a.StartMS, b.StartMS) })
	return sung, rest
}

// splitInstrumental separates from the melody the phrases that the same track plays without lyrics,
// such as introductions and answers between the verses: nobody sings them, so they are not scored.
// A note without a syllable of its own is still singing if it follows straight on from the previous
// one and the syllable may still be sounding.
func splitInstrumental(melody []model.Note, lyrics []model.Syllable) (sung, instrumental []model.Note) {
	syllableMS, endMS := int64(math.MinInt64/2), int64(math.MinInt64/2)
	for _, n := range melody {
		if n.Syllable >= 0 {
			syllableMS = lyrics[n.Syllable].StartMS
		} else if n.StartMS > endMS+extendNoteMS || n.StartMS > syllableMS+maxLoneSyllableMS {
			instrumental = append(instrumental, n)
			continue
		}
		endMS = n.EndMS()
		sung = append(sung, n)
	}
	return sung, instrumental
}

// setLyricDurations makes each syllable last until the end of the notes it is sung on or, without a
// melody, until the next one.
func setLyricDurations(k *model.Karaoke) {
	lyrics := k.Lyrics
	ends := make([]int64, len(lyrics))
	syllable, last := -1, int64(0)
	for _, n := range k.Melody {
		if n.Syllable >= 0 {
			syllable = n.Syllable
		} else if n.StartMS > last+extendNoteMS {
			syllable = -1 // after a rest, it is no longer the same syllable
		}
		last = n.EndMS()
		if syllable >= 0 {
			ends[syllable] = last
		}
	}
	next := int64(math.MaxInt64) // start of the next syllable that starts later
	for i := len(lyrics) - 1; i >= 0; i-- {
		s := &lyrics[i]
		if i+1 < len(lyrics) && lyrics[i+1].StartMS > s.StartMS {
			next = lyrics[i+1].StartMS
		}
		end := ends[i]
		if end <= s.StartMS {
			end = s.StartMS + maxLoneSyllableMS
		}
		s.DurationMS = min(end, next) - s.StartMS
	}
}
