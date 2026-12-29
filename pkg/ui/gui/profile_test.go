package gui

import (
	"path/filepath"
	"strings"
	"testing"

	"pioke/pkg/playback"
	"pioke/pkg/profile"
	"pioke/pkg/scoring"
	"pioke/pkg/synth"
)

func TestSavedPreferences(t *testing.T) {
	p, err := profile.Load(filepath.Join(t.TempDir(), profile.FileName))
	if err != nil {
		t.Fatal(err)
	}
	first := &App{profile: p, volume: 60, sel: NewSelectScreen(nil, Settings{Timbre: synth.TimbreKarplus, Record: true, Preset: scoring.PresetEasy})}
	first.savePreferences()

	second := &App{profile: p, volume: 100, preset: scoring.PresetMedium, opts: playback.Options{Timbre: synth.TimbreReal}}
	second.usePreferences()
	if o := second.opts; o.Timbre != synth.TimbreKarplus || !o.Record || !o.NoGuide || second.preset != scoring.PresetEasy || second.volume != 60 {
		t.Errorf("preferences applied: %+v, level %s, volume %d", o, second.preset.Name, second.volume)
	}

	third := &App{profile: p, preset: scoring.PresetHard, opts: playback.Options{Timbre: synth.TimbreReal}, given: map[string]bool{"timbre": true, "level": true}}
	third.usePreferences()
	if third.opts.Timbre != synth.TimbreReal || third.preset != scoring.PresetHard || !third.opts.Record {
		t.Errorf("the flags should outweigh them: %+v, level %s", third.opts, third.preset.Name)
	}
}

func TestOnlyFairScoresBecomeRecords(t *testing.T) {
	p, err := profile.Load(filepath.Join(t.TempDir(), profile.FileName))
	if err != nil {
		t.Fatal(err)
	}
	finish := func(score float64, speed int, stoppedAtMS int64) string {
		a := &App{profile: p, songFile: "songs/a.mxl", songSpeed: speed, sel: NewSelectScreen(nil, Settings{Speed: speed, Preset: scoring.PresetEasy})}
		a.result = NewResultScreen(nil, "A")
		a.result.SetPartial(stoppedAtMS, 10000)
		a.updateRecord(scoring.Result{Preset: scoring.PresetEasy, FinalScore: score, CoverageScore: 100, Notes: make([]scoring.NoteBreakdown, 3)})
		return a.result.record
	}
	for _, tc := range []struct {
		score    float64
		speed    int
		stopped  int64
		contains string
		best     int
	}{
		{99, 100, 5000, "", 0},
		{99, 80, 0, "", 0},
		{70.4, 100, 0, "first record", 70},
		{60, 100, 0, "Your record: 70", 70},
		{85, 110, 0, "New record! The previous one was 70", 85},
	} {
		got := finish(tc.score, tc.speed, tc.stopped)
		best, _ := p.Best("a.mxl", "easy")
		if !strings.Contains(got, tc.contains) || (tc.contains == "") != (got == "") || best != tc.best {
			t.Errorf("%+v: message %q, record %d", tc, got, best)
		}
	}
}
