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
		{"flag depois", []string{"a.wav", "-level", "hard"}, "hard", false, []string{"a.wav"}, false},
		{"flag antes", []string{"-level=easy", "a.wav"}, "easy", false, []string{"a.wav"}, false},
		{"dos dois lados", []string{"-record", "a.wav", "--level=hard"}, "hard", true, []string{"a.wav"}, false},
		{"arquivo com nome igual ao valor", []string{"-level", "hard", "hard"}, "hard", false, []string{"hard"}, false},
		{"separador", []string{"--", "-level", "x"}, "medium", false, []string{"-level", "x"}, false},
		{"sem argumentos", nil, "medium", false, nil, false},
		{"flag desconhecida", []string{"a.wav", "-nope"}, "", false, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := flag.NewFlagSet("teste", flag.ContinueOnError)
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
				t.Errorf("level=%q record=%v posicionais=%v", *level, *record, got)
			}
		})
	}
}
