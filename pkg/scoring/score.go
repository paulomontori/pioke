package scoring

import (
	"math"
	"sort"

	"pioke/pkg/model"
)

const (
	// warmupMS is the length of the more forgiving start, counted from the first sung note of the
	// song (an instrumental introduction does not use up this time).
	warmupMS = 3000
	// warmupPenaltyFactor multiplies the points lost in pitch and rhythm in that stretch: 20% less
	// strict.
	warmupPenaltyFactor = 0.8
)

// NoteBreakdown is the result of comparing a ReferenceNote with the recording: enough for the UI to
// highlight which parts were sung well or badly.
type NoteBreakdown struct {
	ReferenceNote

	Covered         bool    // a voice was detected in this note's time window
	CentsDeviation  float64 // average deviation in cents (with the octave correction already applied, if the preset corrects it); only meaningful when Covered
	OctaveCorrected bool    // the octave correction changed the result (only relevant outside OctaveStrict)
	PitchScore      float64 // 0-100

	OnsetDeviationMS int64   // detected onset - reference start_ms (ms; negative = early); only meaningful when Covered
	RhythmScore      float64 // 0-100

	Warmup bool // note in the more forgiving start of the song (see warmupMS); PitchScore and RhythmScore already have the discount

	Score float64 // combination of PitchScore and RhythmScore for this note (preset weights, renormalized)
}

// Result is the full result of rating a recording against a song's reference melody, under a
// ScoringPreset.
type Result struct {
	Preset ScoringPreset

	FinalScore    float64 // 0-100
	PitchScore    float64 // 0-100, average over all the notes
	RhythmScore   float64 // 0-100, average over all the notes
	CoverageScore float64 // 0-100, % of notes with a voice detected

	Notes []NoteBreakdown

	// SpeakerOnly says that the recording only has what the speakers played, with nobody singing
	// (see isSpeakerOnly). The score is not reliable in that case.
	SpeakerOnly bool
}

// Score compares the recording (recordingPCM: 16-bit little-endian mono PCM, the same format saved
// by audio.MicRecorder/audio.WriteWAV) with the reference vocal melody extracted from song, under
// the given difficulty preset.
//
// playbackOffsetMS is the RecordingMeta.PlaybackOffsetMS saved with the recording (see
// pkg/playback.RecordingMeta): how many ms after the start of the recording the song actually began
// to play. It is used to convert the time of the timeline (relative to the start of the song) into
// the time of the recording (relative to the start of the captured WAV).
//
// playbackPCM is the audio that played during the recording (16-bit stereo PCM), used to notice
// when the microphone only picked up the speakers. It may be nil, if not known.
func Score(song *model.Karaoke, recordingPCM []byte, sampleRate int, playbackOffsetMS int64, preset ScoringPreset, playbackPCM []byte) Result {
	notes := ExtractReferenceNotes(song)
	cfg := DefaultAnalysisConfig(sampleRate)
	recording := DecodePCM16Mono(recordingPCM)
	frames := AnalyzePCM(recording, cfg)

	result := scoreFrames(notes, frames, playbackOffsetMS+soundDelay(notes, frames, playbackOffsetMS, preset), preset)
	result.SpeakerOnly = isSpeakerOnly(recording, playbackPCM, sampleRate, playbackOffsetMS)
	return result
}

const (
	maxSoundDelayMS  = 320
	soundDelayStepMS = 40
	// minDelayGain is how many points the delay has to explain to be valid: small differences are
	// chance.
	minDelayGain = 3
)

// soundDelay estimates how late the voice arrives in the recording. The sound takes a while to come
// out of the speakers or headphones (wireless ones take up to 200ms) and to come back through the
// microphone, and that delay, the same throughout the song, is not the singer's fault.
func soundDelay(notes []ReferenceNote, frames []Frame, playbackOffsetMS int64, preset ScoringPreset) int64 {
	preset.PitchFloor, preset.RhythmFloor, preset.Generosity = 0, 0, 0 // the comparison has to be strict
	var delay int64
	best := scoreFrames(notes, frames, playbackOffsetMS, preset).FinalScore + minDelayGain
	for d := int64(soundDelayStepMS); d <= maxSoundDelayMS; d += soundDelayStepMS {
		if s := scoreFrames(notes, frames, playbackOffsetMS+d, preset).FinalScore; s > best {
			best, delay = s, d
		}
	}
	return delay
}

// scoreFrames compares the notes with the frames of the recording, in which the song starts at
// playbackOffsetMS.
func scoreFrames(notes []ReferenceNote, frames []Frame, playbackOffsetMS int64, preset ScoringPreset) Result {
	breakdown := make([]NoteBreakdown, len(notes))
	var sumPitch, sumRhythm float64
	var covered int

	for i, note := range notes {
		startRec := note.StartMS + playbackOffsetMS
		endRec := startRec + note.DurationMS

		prevEndRec := int64(math.MinInt64 / 2)
		if i > 0 {
			prevEndRec = notes[i-1].StartMS + playbackOffsetMS + notes[i-1].DurationMS
		}
		nextStartRec := int64(math.MaxInt64 / 2)
		if i+1 < len(notes) {
			nextStartRec = notes[i+1].StartMS + playbackOffsetMS
		}

		warmup := note.StartMS < notes[0].StartMS+warmupMS
		nb := scoreNote(note, frames, startRec, endRec, prevEndRec, nextStartRec, preset, warmup)
		breakdown[i] = nb

		sumPitch += nb.PitchScore
		sumRhythm += nb.RhythmScore
		if nb.Covered {
			covered++
		}
	}

	result := Result{Preset: preset, Notes: breakdown}
	if len(notes) == 0 {
		return result
	}

	result.PitchScore = sumPitch / float64(len(notes))
	result.RhythmScore = sumRhythm / float64(len(notes))
	result.CoverageScore = 100 * float64(covered) / float64(len(notes))
	result.FinalScore = (preset.WeightPitch*result.PitchScore +
		preset.WeightRhythm*result.RhythmScore +
		preset.WeightCoverage*result.CoverageScore) / 100

	return result
}

// scoreNote rates a single reference note against the voiced frames of the recording.
//
// startRec/endRec delimit the exact window of the note (in recording time) used for the pitch
// comparison and to decide whether the note is "covered" (had a voice detected).
// prevEndRec/nextStartRec (end of the previous note / start of the next, also in recording time)
// limit a wider search for the onset, for the rhythm score. It is wider than the pitch window on
// purpose, since a large time deviation is exactly what this score exists to capture: if the onset
// search used the same strict window, singing early or late enough to miss the window would zero
// the rhythm because of "coverage" instead of deviation, hiding the real reason.
func scoreNote(note ReferenceNote, frames []Frame, startRec, endRec, prevEndRec, nextStartRec int64, preset ScoringPreset, warmup bool) NoteBreakdown {
	nb := NoteBreakdown{ReferenceNote: note, Warmup: warmup}

	pitchFrames := framesInWindow(frames, startRec, endRec)
	nb.Covered = len(pitchFrames) > 0
	if nb.Covered {
		nb.CentsDeviation, nb.OctaveCorrected, nb.PitchScore = scorePitch(pitchFrames, note.FreqHz, preset)
		nb.PitchScore = ease(nb.PitchScore, preset.PitchFloor, preset.Generosity)
		if warmup {
			nb.PitchScore = easeWarmup(nb.PitchScore)
		}
	}

	searchStart := max(startRec-2*preset.TimeToleranceMS, prevEndRec)
	searchEnd := min(endRec, nextStartRec)
	onsetFrames := framesInWindow(frames, searchStart, searchEnd)
	if onsetMS, hasOnset := firstVoicedOnset(onsetFrames); hasOnset {
		nb.OnsetDeviationMS = onsetMS - startRec
		nb.RhythmScore = scoreFromDeviation(float64(abs64(nb.OnsetDeviationMS)), float64(preset.TimeToleranceMS))
		nb.RhythmScore = ease(nb.RhythmScore, preset.RhythmFloor, preset.Generosity)
		if warmup {
			nb.RhythmScore = easeWarmup(nb.RhythmScore)
		}
	}

	if nb.Covered {
		weightSum := preset.WeightPitch + preset.WeightRhythm
		if weightSum > 0 {
			nb.Score = (preset.WeightPitch*nb.PitchScore + preset.WeightRhythm*nb.RhythmScore) / weightSum
		}
	}

	return nb
}

// ease turns the raw score of a sung note (0-100) into the one the person sees: never below floor,
// and pulled up according to generosity (0 = not at all, 1 = the maximum). The top hardly changes:
// up to 92 the score rises easily, and from there to 100 only by singing well.
func ease(score, floor, generosity float64) float64 {
	const (
		generousUpTo = 92
		goodRaw      = 85 // raw score that is already worth generousUpTo with maximum generosity
	)
	knee := goodRaw + (generousUpTo-goodRaw)*(1-generosity) // the raw score worth generousUpTo at this level
	if score >= knee {
		return generousUpTo + (100-generousUpTo)*(score-knee)/(100-knee)
	}
	return floor + (generousUpTo-floor)*math.Pow(score/knee, 1-generosity/2)
}

// easeWarmup gives back part of the points lost on a note at the start of the song. It only applies
// to notes that were sung: staying silent earns no points.
func easeWarmup(score float64) float64 {
	return 100 - (100-score)*warmupPenaltyFactor
}

// framesInWindow returns the voiced frames whose TimeMS falls in [startMS, endMS). frames is
// assumed to be sorted by TimeMS (guaranteed by AnalyzePCM).
func framesInWindow(frames []Frame, startMS, endMS int64) []Frame {
	lo := sort.Search(len(frames), func(i int) bool { return frames[i].TimeMS >= startMS })
	hi := sort.Search(len(frames), func(i int) bool { return frames[i].TimeMS >= endMS })
	if lo >= hi {
		return nil
	}

	var out []Frame
	for _, f := range frames[lo:hi] {
		if f.Voiced {
			out = append(out, f)
		}
	}
	return out
}

// firstVoicedOnset returns the TimeMS of the first voiced frame (the list has already been filtered
// by framesInWindow, so it is just the first element).
func firstVoicedOnset(voiced []Frame) (int64, bool) {
	if len(voiced) == 0 {
		return 0, false
	}
	return voiced[0].TimeMS, true
}

// scorePitch computes the deviation in cents (with octave correction according to
// preset.OctaveErrorMode) and the pitch score of a note, from the voiced frames in that note's
// window.
func scorePitch(voiced []Frame, targetFreq float64, preset ScoringPreset) (avgCents float64, octaveCorrected bool, pitchScore float64) {
	if len(voiced) == 0 || targetFreq <= 0 {
		return 0, false, 0
	}

	var sumCents, sumScore float64
	var anyShift bool
	for _, f := range voiced {
		if f.FreqHz <= 0 {
			continue
		}
		rawCents := 1200 * math.Log2(f.FreqHz/targetFreq)

		cents := rawCents
		shifted := false
		if preset.OctaveErrorMode != OctaveStrict {
			k := math.Round(rawCents / 1200)
			cents = rawCents - k*1200
			shifted = k != 0
		}

		frameScore := scoreFromCents(math.Abs(cents), preset.CentsFullScoreAbs, preset.CentsZeroScoreAbs)
		if shifted && preset.OctaveErrorMode == OctavePenalize {
			frameScore *= preset.OctavePenaltyFactor
		}

		sumCents += cents
		sumScore += frameScore
		anyShift = anyShift || shifted
	}

	n := float64(len(voiced))
	return sumCents / n, anyShift, sumScore / n
}

// scoreFromCents maps a pitch deviation (cents, absolute value) to a score of 0-100: maximum up to
// fullScoreAbs, zero from zeroScoreAbs on, linear in between.
func scoreFromCents(absCents, fullScoreAbs, zeroScoreAbs float64) float64 {
	switch {
	case absCents <= fullScoreAbs:
		return 100
	case absCents >= zeroScoreAbs:
		return 0
	default:
		return 100 * (zeroScoreAbs - absCents) / (zeroScoreAbs - fullScoreAbs)
	}
}

// scoreFromDeviation maps an absolute deviation (e.g. ms of onset) to a score of 0-100: 100 at
// deviation 0, falling linearly to 0 at deviation == tolerance.
func scoreFromDeviation(absDeviation, tolerance float64) float64 {
	if tolerance <= 0 {
		if absDeviation <= 0 {
			return 100
		}
		return 0
	}
	score := 100 * (1 - absDeviation/tolerance)
	if score < 0 {
		return 0
	}
	if score > 100 {
		return 100
	}
	return score
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
