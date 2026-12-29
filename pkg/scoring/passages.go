package scoring

import "strings"

const (
	// A passage joins some neighboring notes, for the person to recognize by the lyrics where they
	// did well or badly. It ends at the end of a word after passageMinNotes, at a rest in the
	// singing, or at passageMaxNotes in any case.
	passageMinNotes = 5
	passageMaxNotes = 10
	passageGapMS    = 700
	passageLeftover = 3 // fewer notes than this do not make a passage
)

// Passage is a sung passage of the song, with the average score of its notes (0-100; those not sung
// count as 0).
type Passage struct {
	StartMS int64
	Lyric   string
	Score   float64
}

// Passages splits the notes of the result into passages, in the order of the song.
func (r Result) Passages() []Passage {
	var groups [][]NoteBreakdown
	first := 0
	afterPause := false // the current passage started after a rest in the singing
	for i, nb := range r.Notes {
		count := i - first + 1
		last := i == len(r.Notes)-1
		pause := !last && r.Notes[i+1].StartMS-nb.EndMS() >= passageGapMS
		wordEnd := count >= passageMinNotes && strings.HasSuffix(nb.Lyric, " ")
		if !last && !pause && !wordEnd && count < passageMaxNotes {
			continue
		}
		// One or two leftover notes do not say much by themselves: they stay in the previous
		// passage.
		if n := len(groups); count < passageLeftover && n > 0 && !afterPause {
			groups[n-1] = r.Notes[first-len(groups[n-1]) : i+1]
		} else {
			groups = append(groups, r.Notes[first:i+1])
		}
		first = i + 1
		afterPause = pause
	}

	passages := make([]Passage, len(groups))
	for i, notes := range groups {
		var lyric strings.Builder
		var sum float64
		for _, nb := range notes {
			lyric.WriteString(nb.Lyric)
			sum += nb.Score
		}
		passages[i] = Passage{
			StartMS: notes[0].StartMS,
			Lyric:   strings.TrimSpace(lyric.String()),
			Score:   sum / float64(len(notes)),
		}
	}
	return passages
}

// BestAndWorst returns the best and the worst passage. ok is false when there are no two passages
// with different scores to compare.
func (r Result) BestAndWorst() (best, worst Passage, ok bool) {
	passages := r.Passages()
	if len(passages) == 0 {
		return Passage{}, Passage{}, false
	}
	best, worst = passages[0], passages[0]
	for _, p := range passages[1:] {
		if p.Score > best.Score {
			best = p
		}
		if p.Score < worst.Score {
			worst = p
		}
	}
	return best, worst, best.Score > worst.Score
}

// Verdict says what can be concluded from a rating.
type Verdict int

const (
	// VerdictOK: the score is valid.
	VerdictOK Verdict = iota
	// VerdictNoMelody: the song has no melody notes to compare with.
	VerdictNoMelody
	// VerdictNoVoice: no voice was picked up.
	VerdictNoVoice
	// VerdictSpeakerOnly: the microphone only picked up the speakers (see Result.SpeakerOnly).
	VerdictSpeakerOnly
)

// Verdict classifies the result. Only with VerdictOK should the score be shown as the singer's.
func (r Result) Verdict() Verdict {
	switch {
	case len(r.Notes) == 0:
		return VerdictNoMelody
	case r.CoverageScore == 0:
		return VerdictNoVoice
	case r.SpeakerOnly:
		return VerdictSpeakerOnly
	default:
		return VerdictOK
	}
}
