// Package cli implements the PioKe command line, shared by the two entry points (main.go at the
// root and cmd/pioke-cli).
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"pioke/pkg/audio"
	"pioke/pkg/cliflags"
	"pioke/pkg/i18n"
	"pioke/pkg/playback"
	"pioke/pkg/scoring"
	"pioke/pkg/song"
	"pioke/pkg/soundfont"
	"pioke/pkg/synth"
	"pioke/pkg/ui/gui"
	"pioke/pkg/ui/tui"
)

const (
	defaultSong = "songs/atirei-o-pau-no-gato.musicxml"
	songsDir    = "songs"

	uiTUI = "tui"
	uiGUI = "gui"
)

// Main runs PioKe with the given arguments (without the program name) and returns the process exit
// code.
func Main(args []string) int {
	i18n.Set(language(args))

	// The "score" subcommand has its own flags and does not go through the playback flow.
	if len(args) > 0 && args[0] == "score" {
		runScore(args[1:])
		return 0
	}

	if len(args) == 1 && (args[0] == "-version" || args[0] == "--version") {
		fmt.Println("PioKe", version)
		return 0
	}

	cfg, err := parsePlayArgs(args, os.Stderr)
	switch {
	case errors.Is(err, flag.ErrHelp):
		return 0
	case err != nil:
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if err := play(cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// playConfig is the result of reading the playback command line.
type playConfig struct {
	ui         string
	outputFile string
	opts       playback.Options
	preset     scoring.ScoringPreset
}

func parsePlayArgs(args []string, output io.Writer) (playConfig, error) {
	fs := flag.NewFlagSet("pioke", flag.ContinueOnError)
	fs.SetOutput(output)
	out := fs.String("out", "", i18n.T("Instead of playing, saves the song to this file, as MP3 or WAV depending on the extension (e.g. song.mp3)"))
	timbreName := fs.String("timbre", "", i18n.T("Timbre: real (default, recorded instruments), additive (synthesizer, lighter) or karplus (plucked string)"))
	font := fs.String("soundfont", "", i18n.T("A .sf2 file with other instruments for the real timbre (default: ")+localFontName+i18n.T(", if it is in the program's folder)"))
	record := fs.Bool("record", false, i18n.T("Records the microphone during playback (saved in recordings/), to rate the singing afterwards"))
	guide := fs.Bool("guide", true, i18n.T("Plays the guide melody; use -guide=false to record with loudspeakers without the guide leaking into the microphone"))
	guideVolume := fs.Int("guide-volume", 100, i18n.T("Volume of the guide melody relative to normal, from 1 to 100"))
	level := fs.String("level", "medium", i18n.T("Difficulty of the score shown after singing with -record: easy, medium or hard"))
	transpose := fs.Int("transpose", 0, i18n.T("Changes the key, in semitones, from -12 to 12 (e.g. -2 lowers it by a whole tone)"))
	speed := fs.Int("speed", 100, i18n.T("Song speed, as a percentage of the original, from 50 to 150"))
	uiName := fs.String("ui", "", i18n.T("Interface: tui (terminal) or gui (window where you pick the songs); the default is ")+defaultUI)
	// language already read this one; here it is only checked and shown in the help.
	lang := fs.String("lang", "", i18n.T("Language: en (English) or pt (Portuguese); the default is the one chosen in the window's settings, or en"))
	fs.Usage = func() {
		fmt.Fprintln(output, i18n.T("usage: pioke [flags] [song]\n       pioke score <recording.wav> [flags]\n       pioke -version"))
		fs.PrintDefaults()
	}

	positional, err := cliflags.ParseInterspersed(fs, args)
	if err != nil {
		return playConfig{}, err
	}
	if *lang != "" {
		if _, err := i18n.Parse(*lang); err != nil {
			return playConfig{}, err
		}
	}
	timbre, err := synth.ParseTimbre(*timbreName)
	if err != nil {
		return playConfig{}, err
	}
	if *out != "" {
		if *out, err = audio.ExportPath(*out); err != nil {
			return playConfig{}, err
		}
	}
	if *font != "" {
		if err := soundfont.Use(*font); err != nil {
			return playConfig{}, err
		}
	}
	preset, err := scoring.PresetByName(*level)
	if err != nil {
		return playConfig{}, err
	}

	if *uiName == "" {
		*uiName = defaultUI
		if *out != "" || len(positional) > 0 {
			*uiName = uiTUI // the song is already known: there is nothing to pick in the window
		}
	}

	cfg := playConfig{
		ui:         *uiName,
		outputFile: *out,
		opts:       playback.Options{Timbre: timbre, Record: *record, NoGuide: !*guide, Transpose: *transpose, Speed: *speed, SongFile: defaultSong},
		preset:     preset,
	}
	if *guideVolume != 100 {
		cfg.opts.GuideVolume = *guideVolume
	}
	switch {
	case *guideVolume < 1 || *guideVolume > 100:
		return playConfig{}, i18n.Errorf("guide volume out of range: %d (use 1 to 100, or -guide=false to turn it off)", *guideVolume)
	case cfg.ui != uiTUI && cfg.ui != uiGUI:
		return playConfig{}, i18n.Errorf("unknown interface: %q (use tui or gui)", cfg.ui)
	case *transpose < -playback.MaxTranspose || *transpose > playback.MaxTranspose:
		return playConfig{}, i18n.Errorf("key change out of range: %d (use -%d to %d)", *transpose, playback.MaxTranspose, playback.MaxTranspose)
	case *speed < playback.MinSpeed || *speed > playback.MaxSpeed:
		return playConfig{}, i18n.Errorf("speed out of range: %d (use %d to %d)", *speed, playback.MinSpeed, playback.MaxSpeed)
	case cfg.outputFile != "" && cfg.opts.Record:
		return playConfig{}, i18n.Error("-out only saves the song, without playing it: do not use it with -record")
	case len(positional) > 1:
		return playConfig{}, i18n.Errorf("give only one song (got: %q)", positional)
	case cfg.ui == uiGUI && (cfg.outputFile != "" || len(positional) > 0):
		return playConfig{}, i18n.Error("with -ui gui the song is picked on screen: use the Export MP3 button instead of -out and do not give a file")
	}
	if len(positional) == 1 {
		cfg.opts.SongFile = positional[0]
	}
	return cfg, nil
}

// givenFlags returns the names of the flags present in args.
func givenFlags(args []string) map[string]bool {
	given := map[string]bool{}
	for _, arg := range args {
		if name := strings.TrimLeft(arg, "-"); name != arg {
			name, _, _ = strings.Cut(name, "=")
			given[name] = true
		}
	}
	return given
}

func play(cfg playConfig) error {
	if path := localFont(); path != "" {
		soundfont.UseLazily(path) // no effect if -soundfont already chose the instruments
	}
	if cfg.ui == uiGUI {
		if err := enterAppDir(); err != nil {
			return err
		}
		return gui.NewApp(songsDir, cfg.opts, cfg.preset, givenFlags(os.Args[1:])).Run()
	}

	if cfg.opts.SongFile == defaultSong && cfg.outputFile == "" {
		if err := enterAppDir(); err != nil {
			return err
		}
	}
	s, err := song.LoadSong(cfg.opts.SongFile)
	if err != nil {
		return i18n.Errorf("error loading the song %s: %w", cfg.opts.SongFile, err)
	}
	s = cfg.opts.Arrange(s)
	if cfg.outputFile != "" {
		if err := playback.Export(s, cfg.outputFile, cfg.opts); err != nil {
			return i18n.Errorf("error exporting the song: %w", err)
		}
		fmt.Println(i18n.T("Song saved to"), cfg.outputFile)
		return nil
	}
	recording, err := playback.Run(s, tui.NewTUI(), cfg.opts)
	if recording != nil {
		fmt.Println(i18n.T("\nWorking out your score..."))
		printScoreReport(s.Title, recording.Score(cfg.preset), partialLabel(s, recording.StoppedAtMS))
	} else if err == nil && cfg.opts.Record && !playback.Scorable(s) {
		fmt.Println(i18n.T("\nThis song has no lyrics or no melody, so it can't be scored."))
	}
	return err
}
