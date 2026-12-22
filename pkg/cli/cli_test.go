package cli

import (
	"io"
	"strings"
	"testing"

	"pioke/pkg/playback"
	"pioke/pkg/scoring"
	"pioke/pkg/synth"
)

func TestParsePlayArgs(t *testing.T) {
	standard := playback.Options{Timbre: synth.TimbreReal, SongFile: defaultSong}
	with := func(change func(*playback.Options)) playback.Options {
		o := standard
		change(&o)
		return o
	}
	tests := []struct {
		args string
		want playConfig
	}{
		{"", playConfig{"tui", "", standard, scoring.PresetMedium}},
		{"a.yaml -timbre karplus -record", playConfig{"tui", "", playback.Options{Timbre: synth.TimbreKarplus, Record: true, SongFile: "a.yaml"}, scoring.PresetMedium}},
		{"-out=x.wav a.yaml", playConfig{"tui", "x.wav", with(func(o *playback.Options) { o.SongFile = "a.yaml" }), scoring.PresetMedium}},
		{"-out musica a.yaml", playConfig{"tui", "musica.mp3", with(func(o *playback.Options) { o.SongFile = "a.yaml" }), scoring.PresetMedium}},
		{"karplus -timbre karplus", playConfig{"tui", "", playback.Options{Timbre: synth.TimbreKarplus, SongFile: "karplus"}, scoring.PresetMedium}},
		{"--ui gui -guide=false", playConfig{"gui", "", with(func(o *playback.Options) { o.NoGuide = true }), scoring.PresetMedium}},
	}
	for _, tt := range tests {
		got, err := parsePlayArgs(strings.Fields(tt.args), io.Discard)
		if err != nil || got != tt.want {
			t.Errorf("%q = %+v (err %v), esperado %+v", tt.args, got, err, tt.want)
		}
	}

	if got, err := parsePlayArgs([]string{"-level", "hard"}, io.Discard); err != nil || got.preset != scoring.PresetHard {
		t.Errorf("-level hard = %+v (err %v)", got.preset, err)
	}

	for _, args := range []string{"-ui web", "-level impossivel", "-soundfont naoexiste.sf2", "-out x.ogg", "-out x.mp3 -record", "-timbre flauta", "a.yaml b.yaml", "a.yaml -nope", "-ui gui -out x.wav"} {
		if _, err := parsePlayArgs(strings.Fields(args), io.Discard); err == nil {
			t.Errorf("%q deveria dar erro", args)
		}
	}
}
