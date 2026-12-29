package cliflags

import (
	"flag"
	"io"
	"slices"
	"testing"
)

func TestParseInterspersed(t *testing.T) {
	tests := []struct {
		name           string
		args           []string
		wantLevel      string
		wantRecord     bool
		wantPositional []string
		wantErr        bool
	}{
		{"flag after", []string{"a.wav", "-level", "hard"}, "hard", false, []string{"a.wav"}, false},
		{"flag before", []string{"-level=easy", "a.wav"}, "easy", false, []string{"a.wav"}, false},
		{"on both sides", []string{"-record", "a.wav", "--level=hard"}, "hard", true, []string{"a.wav"}, false},
		{"file with the same name as the value", []string{"-level", "hard", "hard"}, "hard", false, []string{"hard"}, false},
		{"separator", []string{"--", "-level", "x"}, "medium", false, []string{"-level", "x"}, false},
		{"no arguments", nil, "medium", false, nil, false},
		{"unknown flag", []string{"a.wav", "-nope"}, "", false, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := flag.NewFlagSet("test", flag.ContinueOnError)
			fs.SetOutput(io.Discard)
			level := fs.String("level", "medium", "")
			record := fs.Bool("record", false, "")
			got, err := ParseInterspersed(fs, tt.args)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if *level != tt.wantLevel || *record != tt.wantRecord || !slices.Equal(got, tt.wantPositional) {
				t.Errorf("level=%q record=%v positional=%v", *level, *record, got)
			}
		})
	}
}
