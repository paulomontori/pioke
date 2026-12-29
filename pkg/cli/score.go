package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"pioke/pkg/audio"
	"pioke/pkg/cliflags"
	"pioke/pkg/i18n"
	"pioke/pkg/model"
	"pioke/pkg/playback"
	"pioke/pkg/scoring"
	"pioke/pkg/song"
	"pioke/pkg/synth"
)

// runScore implements the "score" subcommand: it rates a recording saved by -record (see
// playback.RecordingMeta) against the reference melody of the original song, at the chosen
// difficulty, and prints the result to the terminal.
func runScore(args []string) {
	fs := flag.NewFlagSet("score", flag.ExitOnError)
	level := fs.String("level", "medium", i18n.T("Difficulty: easy, medium or hard"))
	fs.String("lang", "", i18n.T("Language: en (English) or pt (Portuguese); the default is the one chosen in the window's settings, or en")) // already read by language
	songFile := fs.String("song", "", i18n.T("Path of the reference song (default: the one in the recording's metadata)"))
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, i18n.T("usage: pioke-cli score <recording.wav> [-level easy|medium|hard] [-song song.yaml]"))
		fs.PrintDefaults()
	}
	positional, err := cliflags.ParseInterspersed(fs, args)
	if err != nil || len(positional) != 1 {
		fs.Usage()
		os.Exit(1)
	}
	wavPath := positional[0]

	meta, err := loadRecordingMeta(wavPath)
	if err != nil {
		log.Fatalf(i18n.T("error loading the recording's metadata: %v"), err)
	}

	sf := *songFile
	if sf == "" {
		sf = meta.SongFile
	}
	if sf == "" {
		log.Fatal(i18n.T("could not tell which song is the reference (metadata without song_file); give it with -song"))
	}

	s, err := song.LoadSong(sf)
	if err != nil {
		log.Fatalf(i18n.T("error loading the song %s: %v\n"), sf, err)
	}

	// The score compares with the song as it was played, in the same key and at the same speed.
	s = playback.Options{Transpose: meta.Transpose, Speed: meta.Speed}.Arrange(s)

	preset, err := scoring.PresetByName(*level)
	if err != nil {
		log.Fatalf("%v", err)
	}

	pcm, sampleRate, channels, err := audio.ReadWAV(wavPath)
	if err != nil {
		log.Fatalf(i18n.T("error reading the recording %s: %v"), wavPath, err)
	}
	if channels != 1 {
		log.Fatalf(i18n.T("the recording %s has %d channels; expected mono (1 channel)"), wavPath, channels)
	}

	result := scoring.Score(playback.Until(s, meta.StoppedAtMS), pcm, sampleRate, meta.PlaybackOffsetMS, preset, playedAudio(s, meta))
	title := meta.SongTitle
	if title == "" {
		title = wavPath
	}
	printScoreReport(title, result, partialLabel(s, meta.StoppedAtMS))
}

// playedAudio rebuilds the audio that was playing during the recording, or returns nil if the
// metadata does not say which timbre it had.
func playedAudio(s *model.Karaoke, meta playback.RecordingMeta) []byte {
	if meta.Timbre == "" {
		return nil
	}
	timbre, err := synth.ParseTimbre(meta.Timbre)
	if err != nil {
		return nil
	}
	return playback.Render(s, playback.Options{Timbre: timbre, NoGuide: meta.NoGuide, GuideVolume: meta.GuideVolume})
}

// loadRecordingMeta reads the metadata .json that -record saves next to the .wav (same base name,
// see playback.finishRecording).
func loadRecordingMeta(wavPath string) (playback.RecordingMeta, error) {
	metaPath := strings.TrimSuffix(wavPath, filepath.Ext(wavPath)) + ".json"
	data, err := os.ReadFile(metaPath)
	if err != nil {
		return playback.RecordingMeta{}, i18n.Errorf("could not read %s (expected next to the WAV, written by -record): %w", metaPath, err)
	}
	var meta playback.RecordingMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return playback.RecordingMeta{}, i18n.Errorf("invalid metadata in %s: %w", metaPath, err)
	}
	return meta, nil
}

// partialLabel says how far the score goes for a song that was interrupted at stoppedAtMS; it is
// empty if the song played to the end.
func partialLabel(s *model.Karaoke, stoppedAtMS int64) string {
	if stoppedAtMS <= 0 {
		return ""
	}
	clock := func(ms int64) string { return fmt.Sprintf("%02d:%02d", ms/60000, ms/1000%60) }
	return i18n.Sprintf("Partial score: the song was stopped at %s of %s.", clock(stoppedAtMS), clock(s.DurationMS))
}

// printScoreReport prints the result to the terminal: final score, the three components that make
// it up, and the details of each note (syllable, whether it was covered, pitch deviation in cents
// and onset deviation in ms).
func printScoreReport(title string, result scoring.Result, partial string) {
	fmt.Printf(i18n.T("\n%s (level: %s)\n"), title, result.Preset.Name)
	if partial != "" {
		fmt.Println(partial)
	}
	switch result.Verdict() {
	case scoring.VerdictNoMelody:
		fmt.Println(i18n.T("This song's melody is not in the file, so the singing can't be scored."))
		return
	case scoring.VerdictNoVoice:
		fmt.Println(i18n.T("No voice was picked up. Check that the right microphone is on."))
		return
	}
	fmt.Printf(i18n.T("Final score: %.0f/100\n"), result.FinalScore)
	fmt.Printf(i18n.T("  Pitch:     %5.1f  (weight %.0f%%)\n"), result.PitchScore, result.Preset.WeightPitch)
	fmt.Printf(i18n.T("  Rhythm:    %5.1f  (weight %.0f%%)\n"), result.RhythmScore, result.Preset.WeightRhythm)
	fmt.Printf(i18n.T("  Coverage:  %5.1f  (weight %.0f%%)\n"), result.CoverageScore, result.Preset.WeightCoverage)

	if result.SpeakerOnly {
		fmt.Println(i18n.T("\nWarning: the recording seems to have only the sound of the speakers, with nobody singing."))
		fmt.Println(i18n.T("This score is not reliable. Sing closer to the microphone or use headphones."))
	}

	if best, worst, ok := result.BestAndWorst(); ok {
		fmt.Printf(i18n.T("\nBest part:   %q (%.0f)\n"), best.Lyric, best.Score)
		fmt.Printf(i18n.T("To improve:  %q (%.0f)\n"), worst.Lyric, worst.Score)
	}

	fmt.Println(i18n.T("\nNote by note (* = more forgiving start):"))
	for _, nb := range result.Notes {
		lyric := nb.Lyric
		if lyric == "" {
			lyric = i18n.T("(no syllable)")
		}
		if !nb.Covered {
			if nb.RhythmScore > 0 || nb.OnsetDeviationMS != 0 {
				fmt.Printf(i18n.T("  [%6dms] %-4s %-12s -- no pitch captured during the note (onset %+dms)\n"), nb.StartMS, nb.Pitch, lyric, nb.OnsetDeviationMS)
			} else {
				fmt.Printf(i18n.T("  [%6dms] %-4s %-12s -- no voice detected\n"), nb.StartMS, nb.Pitch, lyric)
			}
			continue
		}
		warmupMark := ""
		if nb.Warmup {
			warmupMark = " *"
		}
		octaveMark := ""
		if nb.OctaveCorrected {
			octaveMark = i18n.T(" (octave)")
		}
		fmt.Printf(i18n.T("  [%6dms] %-4s %-12s pitch %5.1f (%+.0fct%s)  rhythm %5.1f (%+dms)  score %5.1f%s\n"),
			nb.StartMS, nb.Pitch, lyric, nb.PitchScore, nb.CentsDeviation, octaveMark, nb.RhythmScore, nb.OnsetDeviationMS, nb.Score, warmupMark)
	}

	worst := worstNotes(result.Notes, 3)
	if len(worst) > 0 {
		fmt.Println(i18n.T("\nNotes to work on:"))
		for _, nb := range worst {
			lyric := nb.Lyric
			if lyric == "" {
				lyric = i18n.T("(no syllable)")
			}
			fmt.Printf(i18n.T("  [%6dms] %-4s %-12s score %.1f\n"), nb.StartMS, nb.Pitch, lyric, nb.Score)
		}
	}
}

// worstNotes returns up to n covered notes with the lowest combined score: the most useful ones to
// show as "this is where you slipped".
func worstNotes(notes []scoring.NoteBreakdown, n int) []scoring.NoteBreakdown {
	var covered []scoring.NoteBreakdown
	for _, nb := range notes {
		if nb.Covered {
			covered = append(covered, nb)
		}
	}
	sort.Slice(covered, func(i, j int) bool { return covered[i].Score < covered[j].Score })
	if len(covered) > n {
		covered = covered[:n]
	}
	return covered
}
