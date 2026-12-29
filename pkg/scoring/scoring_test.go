package scoring

import (
	"math"
	"slices"
	"testing"

	"pioke/pkg/model"
	"pioke/pkg/parser"
	"pioke/pkg/songfile"
	"pioke/pkg/synth"
)

const testSampleRate = 44100

// genSine generates durationMS of a pure sine wave at freqHz, float64 samples normalized to [-1,1].
func genSine(freqHz float64, durationMS int, sampleRate int) []float64 {
	n := durationMS * sampleRate / 1000
	out := make([]float64, n)
	for i := range n {
		t := float64(i) / float64(sampleRate)
		out[i] = 0.5 * math.Sin(2*math.Pi*freqHz*t)
	}
	return out
}

func genSilence(durationMS int, sampleRate int) []float64 {
	return make([]float64, durationMS*sampleRate/1000)
}

func encodePCM16Mono(samples []float64) []byte {
	out := make([]byte, len(samples)*2)
	for i, s := range samples {
		v := int16(s * 32767)
		out[2*i] = byte(uint16(v))
		out[2*i+1] = byte(uint16(v) >> 8)
	}
	return out
}

func TestDetectPitchYIN_KnownFrequency(t *testing.T) {
	const freq = 220.0 // A3
	samples := genSine(freq, 200, testSampleRate)

	cfg := DefaultAnalysisConfig(testSampleRate)
	maxTau := cfg.maxTau()
	result := detectPitchYIN(samples[:2*maxTau], testSampleRate, cfg.MinFreqHz, cfg.MaxFreqHz, cfg.YINThreshold)

	if !result.OK {
		t.Fatalf("want a successful detection for a %.0fHz sine wave", freq)
	}
	if math.Abs(result.FreqHz-freq) > 1.0 {
		t.Errorf("detected frequency = %.2fHz, want ~%.2fHz", result.FreqHz, freq)
	}
	if result.Confidence < 0.9 {
		t.Errorf("confidence = %.2f, want high confidence for a pure sine wave", result.Confidence)
	}
}

func TestAnalyzePCM_SilenceIsUnvoiced(t *testing.T) {
	cfg := DefaultAnalysisConfig(testSampleRate)
	frames := AnalyzePCM(genSilence(500, testSampleRate), cfg)

	if len(frames) == 0 {
		t.Fatal("want frames returned for 500ms of silence")
	}
	for _, f := range frames {
		if f.Voiced {
			t.Errorf("frame at t=%dms marked as voiced during silence", f.TimeMS)
		}
	}
}

// buildTestSong builds a song of two notes (A3=220Hz, D4=293.66Hz) of 400ms each, starting at t=0
// and t=400ms: enough to exercise the reference extraction and the note-by-note scoring.
func buildTestSong() *model.Karaoke {
	return parser.FromSong(&songfile.Song{
		Title: "Test",
		Timeline: []songfile.TimelineEvent{
			{
				TimeMS: 0,
				Syllables: []songfile.Syllable{
					{Text: "la", OffsetMS: 0, DurationMS: 400, Pitch: "A3"},
					{Text: "re", OffsetMS: 400, DurationMS: 400, Pitch: "D4"},
				},
			},
		},
	})
}

func TestExtractReferenceNotes(t *testing.T) {
	notes := ExtractReferenceNotes(buildTestSong())
	if len(notes) != 2 {
		t.Fatalf("want 2 reference notes, got %d", len(notes))
	}
	if notes[0].StartMS != 0 || notes[0].DurationMS != 400 || notes[0].Pitch != "A3" {
		t.Errorf("unexpected note 0 = %+v", notes[0])
	}
	if notes[1].StartMS != 400 || notes[1].DurationMS != 400 || notes[1].Pitch != "D4" {
		t.Errorf("unexpected note 1 = %+v", notes[1])
	}
	if math.Abs(notes[0].FreqHz-220.0) > 0.5 {
		t.Errorf("FreqHz of note 0 = %.2f, want ~220Hz (A3)", notes[0].FreqHz)
	}
}

// buildRecording synthesizes a "recording" that sings each reference note at the frequency given by
// sungFreqOf (which can simulate perfect pitch, singing off key, or silence per note), with the
// onset exactly at the expected time.
func buildRecording(notes []ReferenceNote, sungFreqOf func(i int) float64) []byte {
	var samples []float64
	var cursorMS int64
	for i, n := range notes {
		if n.StartMS > cursorMS {
			samples = append(samples, genSilence(int(n.StartMS-cursorMS), testSampleRate)...)
			cursorMS = n.StartMS
		}
		freq := sungFreqOf(i)
		if freq <= 0 {
			samples = append(samples, genSilence(int(n.DurationMS), testSampleRate)...)
		} else {
			samples = append(samples, genSine(freq, int(n.DurationMS), testSampleRate)...)
		}
		cursorMS += n.DurationMS
	}
	return encodePCM16Mono(samples)
}

func TestScore_PerfectPitch(t *testing.T) {
	song := buildTestSong()
	notes := ExtractReferenceNotes(song)
	pcm := buildRecording(notes, func(i int) float64 { return notes[i].FreqHz })

	result := Score(song, pcm, testSampleRate, 0, PresetMedium, nil)

	if result.FinalScore < 90 {
		t.Errorf("FinalScore = %.1f, want >= 90 for singing in tune and on time", result.FinalScore)
	}
	if result.CoverageScore != 100 {
		t.Errorf("CoverageScore = %.1f, want 100", result.CoverageScore)
	}
	for _, nb := range result.Notes {
		if !nb.Covered {
			t.Errorf("note %q not covered, want full coverage", nb.Pitch)
		}
		if nb.PitchScore < 90 {
			t.Errorf("note %q PitchScore = %.1f, want high", nb.Pitch, nb.PitchScore)
		}
	}
}

func TestScore_OffKeyLowersScore(t *testing.T) {
	song := buildTestSong()
	notes := ExtractReferenceNotes(song)
	// sings a whole tone (200 cents) above the target on every note, well beyond the threshold even
	// for easy.
	pcm := buildRecording(notes, func(i int) float64 { return notes[i].FreqHz * math.Pow(2, 200.0/1200.0) })

	result := Score(song, pcm, testSampleRate, 0, PresetHard, nil)

	if result.PitchScore > easeWarmup(0)+0.1 {
		t.Errorf("PitchScore = %.1f, want low for a 200 cent deviation at the hard level", result.PitchScore)
	}
}

func TestScore_SilenceGivesZeroCoverage(t *testing.T) {
	song := buildTestSong()
	notes := ExtractReferenceNotes(song)
	pcm := buildRecording(notes, func(i int) float64 { return -1 }) // silence on both notes

	result := Score(song, pcm, testSampleRate, 0, PresetEasy, nil)

	if result.CoverageScore != 0 {
		t.Errorf("CoverageScore = %.1f, want 0 for a silent recording", result.CoverageScore)
	}
	if result.FinalScore != 0 {
		t.Errorf("FinalScore = %.1f, want 0 when no note was covered", result.FinalScore)
	}
}

func TestScore_OctaveErrorModes(t *testing.T) {
	song := buildTestSong()
	notes := ExtractReferenceNotes(song)
	// sings an octave above on every note.
	pcm := buildRecording(notes, func(i int) float64 { return notes[i].FreqHz * 2 })

	pitchWith := func(mode OctaveErrorMode) float64 {
		preset := PresetHard
		preset.OctaveErrorMode, preset.OctavePenaltyFactor = mode, 0.5
		return Score(song, pcm, testSampleRate, 0, preset, nil).PitchScore
	}
	ignored, penalized, strict := pitchWith(OctaveIgnore), pitchWith(OctavePenalize), pitchWith(OctaveStrict)
	if ignored < 90 {
		t.Errorf("octave ignored: PitchScore = %.1f, want high", ignored)
	}
	// The test song fits entirely in the more forgiving start, where getting everything wrong is
	// worth 20, not 0.
	if strict > easeWarmup(0)+0.1 {
		t.Errorf("octave not corrected: PitchScore = %.1f, want low", strict)
	}
	if penalized <= strict || penalized >= ignored {
		t.Errorf("partial penalty: PitchScore = %.1f, want between %.1f and %.1f", penalized, strict, ignored)
	}

	// Each voice sings in its own octave: no level takes points off for that.
	for _, preset := range []ScoringPreset{PresetEasy, PresetMedium, PresetHard} {
		if got := Score(song, pcm, testSampleRate, 0, preset, nil).PitchScore; got < 90 {
			t.Errorf("%s: singing an octave above got %.1f in pitch", preset.Name, got)
		}
	}
}

func TestScore_PlaybackOffsetAlignsTimeline(t *testing.T) {
	song := buildTestSong()
	notes := ExtractReferenceNotes(song)
	const offsetMS = 1200

	// simulates a recording that started 1200ms before the playback: offsetMS of silence, then the
	// song sung in tune.
	var samples []float64
	samples = append(samples, genSilence(offsetMS, testSampleRate)...)
	rec := buildRecording(notes, func(i int) float64 { return notes[i].FreqHz })
	samples = append(samples, DecodePCM16Mono(rec)...)
	pcm := encodePCM16Mono(samples)

	result := Score(song, pcm, testSampleRate, offsetMS, PresetMedium, nil)
	if result.CoverageScore != 100 {
		t.Errorf("CoverageScore = %.1f, want 100 when the offset is applied correctly", result.CoverageScore)
	}
	if result.FinalScore < 85 {
		t.Errorf("FinalScore = %.1f, want high when the timeline is aligned by playback_offset_ms", result.FinalScore)
	}
}

func TestPresetByName(t *testing.T) {
	for _, name := range []string{"easy", "medium", "hard", "HARD"} {
		if _, err := PresetByName(name); err != nil {
			t.Errorf("PresetByName(%q) returned an unexpected error: %v", name, err)
		}
	}
	if _, err := PresetByName("impossible"); err == nil {
		t.Error("PresetByName with an invalid name should return an error")
	}
}

// The Karplus-Strong timbre has to sound in tune: measure the actual frequency of each note with
// YIN.
func TestKarplusIsInTune(t *testing.T) {
	cfg := DefaultAnalysisConfig(testSampleRate)
	cfg.MaxFreqHz = 1500
	cfg.MinRMS = 0
	for _, note := range []string{"A2", "E3", "A3", "C4", "A4", "E5", "A5", "C6"} {
		freq, _ := synth.NoteNameToFrequency(note)
		stereo := synth.RenderSequenceKS([]synth.Segment{{Freqs: []float64{freq}, DurationMS: 600}})
		interleaved := DecodePCM16Mono(stereo)
		mono := make([]float64, len(interleaved)/2)
		for i := range mono {
			mono[i] = interleaved[2*i]
		}

		var cents []float64
		for _, f := range AnalyzePCM(mono[testSampleRate/10:], cfg) {
			if f.Voiced {
				// The string starts from random noise: sometimes the fundamental comes out weak and
				// YIN reads the note an octave above. Only the tuning matters here, so octaves are
				// discounted.
				c := 1200 * math.Log2(f.FreqHz/freq)
				cents = append(cents, c-1200*math.Round(c/1200))
			}
		}
		if len(cents) == 0 {
			t.Errorf("%s: no voiced frames", note)
			continue
		}
		slices.Sort(cents)
		median := cents[len(cents)/2]
		t.Logf("%s: %+.1f cents", note, median)
		if math.Abs(median) > 6 {
			t.Errorf("%s off key by %+.1f cents", note, median)
		}
	}
}
