package scoring

import (
	"strings"

	"pioke/pkg/i18n"
)

// OctaveErrorMode controls how an octave error (singing the same note one or more octaves above or
// below the target) is treated in a note's pitch score.
type OctaveErrorMode int

const (
	// OctaveIgnore corrects the octave error before scoring and applies no penalty: singing in the
	// wrong octave counts as correct.
	OctaveIgnore OctaveErrorMode = iota
	// OctavePenalize corrects the octave error before scoring, but applies OctavePenaltyFactor to
	// the note's score when the correction was needed.
	OctavePenalize
	// OctaveStrict does not correct the octave: the note is scored by the raw deviation in cents,
	// so singing in the wrong octave normally zeroes that note.
	OctaveStrict
)

// ScoringPreset groups the parameters of a difficulty level. No scoring rule is fixed in the code:
// everything that varies by level lives here, and the final scoring function takes the chosen
// preset as a parameter.
type ScoringPreset struct {
	Name string

	// CentsFullScoreAbs: pitch deviation (absolute value, in cents) up to which the note gets the
	// maximum pitch score (100).
	CentsFullScoreAbs float64
	// CentsZeroScoreAbs: pitch deviation (absolute value, in cents) from which the note gets a
	// pitch score of zero. Between CentsFullScoreAbs and CentsZeroScoreAbs the score falls
	// linearly.
	CentsZeroScoreAbs float64

	// TimeToleranceMS: deviation of the detected onset from the reference note's start_ms at which
	// that note's rhythm score reaches zero (it falls linearly up to there).
	TimeToleranceMS int64

	// PitchFloor and RhythmFloor are the minimum that a sung note gets in each component, no matter
	// how bad; Generosity (0 to 1) says how much the score of reasonable notes is pulled up. See
	// ease.
	PitchFloor  float64
	RhythmFloor float64
	Generosity  float64

	OctaveErrorMode OctaveErrorMode
	// OctavePenaltyFactor multiplies the note's pitch score when an octave correction was applied
	// (only used with OctavePenalize).
	OctavePenaltyFactor float64

	// Weights (0-100, adding up to 100) of each component in the song's final score.
	WeightPitch    float64
	WeightRhythm   float64
	WeightCoverage float64
}

// PresetEasy, PresetMedium and PresetHard are the difficulty levels. PioKe is for fun: singing
// badly gives a score close to 50, singing reasonably well goes over 80, and only those who sing
// almost nothing end up well below that. Close to 100, only by singing really well. That goes for
// easy; in medium and hard the same mistakes cost more and more (TestLevelsDiffer).
// TestSingersGetFairScores checks the ranges with simulated singers.
//
//	                          easy         medium        hard
//	Cents for full score      ±40          ±25           ±15
//	Cents for zero score      ±220         ±160          ±120
//	Time tolerance            ±500ms       ±300ms        ±200ms
//	Pitch/rhythm minimum      18/20        6/8           0/0
//	Generosity                0.6          0.35          0.15
//	Octave error              ignored at every level
//	Pitch/rhythm/cov. weight  70/15/15     70/15/15      80/10/10
//
// The octave does not count as an error because each voice sings in its own: a man normally sings
// an octave below the written melody.
var (
	PresetEasy = ScoringPreset{
		Name:                "easy",
		CentsFullScoreAbs:   40,
		CentsZeroScoreAbs:   220,
		TimeToleranceMS:     500,
		PitchFloor:          18,
		RhythmFloor:         20,
		Generosity:          0.6,
		OctaveErrorMode:     OctaveIgnore,
		OctavePenaltyFactor: 1.0,
		WeightPitch:         70,
		WeightRhythm:        15,
		WeightCoverage:      15,
	}

	PresetMedium = ScoringPreset{
		Name:                "medium",
		CentsFullScoreAbs:   25,
		CentsZeroScoreAbs:   160,
		TimeToleranceMS:     300,
		PitchFloor:          6,
		RhythmFloor:         8,
		Generosity:          0.35,
		OctaveErrorMode:     OctaveIgnore,
		OctavePenaltyFactor: 1.0,
		WeightPitch:         70,
		WeightRhythm:        15,
		WeightCoverage:      15,
	}

	PresetHard = ScoringPreset{
		Name:                "hard",
		CentsFullScoreAbs:   15,
		CentsZeroScoreAbs:   120,
		TimeToleranceMS:     200,
		PitchFloor:          0,
		RhythmFloor:         0,
		Generosity:          0.15,
		OctaveErrorMode:     OctaveIgnore,
		OctavePenaltyFactor: 1.0,
		WeightPitch:         80,
		WeightRhythm:        10,
		WeightCoverage:      10,
	}
)

// InTuneCents is the deviation up to which the voice is shown as in tune while singing: what is
// still worth 70% of the pitch score at this level.
func (p ScoringPreset) InTuneCents() float64 {
	return p.CentsFullScoreAbs + 0.3*(p.CentsZeroScoreAbs-p.CentsFullScoreAbs)
}

// PresetByName resolves "easy", "medium" or "hard" (case-insensitive) to the corresponding
// ScoringPreset.
func PresetByName(name string) (ScoringPreset, error) {
	switch strings.ToLower(name) {
	case "easy":
		return PresetEasy, nil
	case "medium":
		return PresetMedium, nil
	case "hard":
		return PresetHard, nil
	default:
		return ScoringPreset{}, i18n.Errorf("unknown difficulty: %q (use easy, medium or hard)", name)
	}
}
