package cli

import (
	"io"
	"strings"
	"testing"

	"pioke/pkg/playback"
	"pioke/pkg/synth"
)

func TestParsePlayArgs(t *testing.T) {
	additive := playback.Options{Timbre: synth.TimbreAdditive, SongFile: defaultSong}
	with := func(change func(*playback.Options)) playback.Options {
		o := additive
		change(&o)
		return o
	}
	tests := []struct {
		args string
		want playConfig
	}{
		{"", playConfig{"tui", "", additive}},
		{"a.yaml -timbre karplus -record", playConfig{"tui", "", playback.Options{Timbre: synth.TimbreKarplus, Record: true, SongFile: "a.yaml"}}},
		{"-out=x.wav a.yaml", playConfig{"tui", "x.wav", with(func(o *playback.Options) { o.SongFile = "a.yaml" })}},
		{"karplus -timbre karplus", playConfig{"tui", "", playback.Options{Timbre: synth.TimbreKarplus, SongFile: "karplus"}}},
		{"--ui gui -guide=false", playConfig{"gui", "", with(func(o *playback.Options) { o.NoGuide = true })}},
	}
	for _, tt := range tests {
		got, err := parsePlayArgs(strings.Fields(tt.args), io.Discard)
		if err != nil || got != tt.want {
			t.Errorf("%q = %+v (err %v), esperado %+v", tt.args, got, err, tt.want)
		}
	}

	for _, args := range []string{"-ui web", "-timbre flauta", "a.yaml b.yaml", "a.yaml -nope", "-ui gui -out x.wav"} {
		if _, err := parsePlayArgs(strings.Fields(args), io.Discard); err == nil {
			t.Errorf("%q deveria dar erro", args)
		}
	}
}
