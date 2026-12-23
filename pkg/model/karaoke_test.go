package model

import (
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	valid := func() *Karaoke {
		return &Karaoke{
			Title: "T", DurationMS: 1000, Tempos: []Tempo{{BPM: 100}},
			Melody: []Note{{DurationMS: 500, Key: 60, Velocity: 100}, {StartMS: 500, DurationMS: 500, Key: 62, Velocity: 100, Syllable: -1}},
			Lyrics: []Syllable{{DurationMS: 500, Text: "lá"}},
			Tracks: []Track{{Program: 1, Notes: []Note{{DurationMS: 1000, Key: 48, Velocity: 80}}}},
		}
	}
	if err := valid().Validate(); err != nil {
		t.Fatalf("música válida recusada: %v", err)
	}
	for want, breakIt := range map[string]func(*Karaoke){
		"sem título":              func(k *Karaoke) { k.Title = "" },
		"antes de a anterior":     func(k *Karaoke) { k.Melody[0].DurationMS = 600 },
		"sílaba 3 não existe":     func(k *Karaoke) { k.Melody[0].Syllable = 3 },
		"depois do fim da música": func(k *Karaoke) { k.DurationMS = 900 },
		"fora de ordem": func(k *Karaoke) {
			k.Lyrics = append(k.Lyrics, Syllable{StartMS: 400, DurationMS: 1, Text: "b"}, Syllable{DurationMS: 1, Text: "a"})
		},
		"duração de 0 ms": func(k *Karaoke) { k.Tracks[0].Notes[0].DurationMS = 0 },
		"instrumento 0":   func(k *Karaoke) { k.Tracks[0].Program = 0 },
		"tecla 128":       func(k *Karaoke) { k.Melody[1].Key = 128 },
		"Tempos[0]":       func(k *Karaoke) { k.Tempos[0].StartMS = 10 },
	} {
		k := valid()
		breakIt(k)
		if err := k.Validate(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("esperava erro com %q, veio: %v", want, err)
		}
	}
}
