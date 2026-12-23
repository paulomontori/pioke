package model

import (
	"errors"
	"fmt"
)

// Karaoke é a música pronta para tocar, cantar e avaliar, igual para qualquer formato de origem.
// Todos os tempos são absolutos, em ms desde o início da música.
type Karaoke struct {
	Title, Artist string
	Key           string // ex: "Am"; vazio se desconhecido
	TimeSig       string // ex: "3/4"; vazio se desconhecido
	DurationMS    int64  // onde a música acaba; cobre todo o resto

	Tempos []Tempo // em ordem; o primeiro vale desde 0. Vazio se desconhecido
	Melody []Note  // o que se canta; vazia = a música não vale nota
	// MelodyProgram é o instrumento General MIDI (1 a 128) que toca a melodia numa música sem letra;
	// 0 = não informado.
	MelodyProgram int
	Lyrics        []Syllable // a letra, com ou sem melodia
	Chords        []Chord
	Sections      []Section // trechos marcados, como a introdução
	Tracks        []Track   // o acompanhamento
}

type Tempo struct {
	StartMS int64
	BPM     float64
}

// Note é uma nota que soa. Ligaduras já chegam unidas em uma nota só.
type Note struct {
	StartMS, DurationMS int64
	Key                 int // número MIDI, 60 = C4; em Track.Drums, a peça de percussão
	Velocity            int // 1 a 127
	Syllable            int // só em Melody: índice em Lyrics, ou -1 se a nota não tem texto
}

// Syllable é um trecho de letra. O espaço entre palavras vem no fim de Text.
type Syllable struct {
	StartMS, DurationMS int64
	Text                string
	Break               Break // quebra antes desta sílaba
}

type Break int

const (
	NoBreak   Break = iota
	LineBreak       // começa uma linha
	PageBreak       // começa uma tela
)

type Chord struct {
	StartMS, DurationMS int64
	Name                string // ex: "D7/F#"
	Sounds              bool   // toca mesmo com a melodia guia ligada: não há outro som no trecho
}

type Section struct {
	StartMS, DurationMS int64
	Name                string // como aparece na tela, ex: "[INTRO]"
}

// Track é uma linha do acompanhamento, com um só instrumento por vez.
type Track struct {
	Name     string
	Program  int // General MIDI, 1 a 128, no início da faixa; 0 em Drums
	Drums    bool
	Notes    []Note    // em ordem de início
	Controls []Control // em ordem; só o timbre "real" usa
}

// Control muda como a faixa soa a partir de um instante.
type Control struct {
	StartMS int64
	Kind    ControlKind
	Value   int
}

type ControlKind int

const (
	ProgramChange ControlKind = iota // 1 a 128
	Volume                           // CC 7, 0 a 127
	Expression                       // CC 11, 0 a 127
	Pan                              // CC 10, 0 a 127, 64 = centro
	Sustain                          // CC 64, 0 a 127
	PitchBend                        // -8192 a 8191
	BendRange                        // semitons, 2 por padrão
)

// Validate confere as regras que todo tradutor de formato precisa entregar. Os consumidores contam com
// elas e não conferem de novo.
func (k *Karaoke) Validate() error {
	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	// span confere um item de uma lista em ordem e retorna o início dele, para o próximo.
	span := func(list string, i int, previous, start, duration int64) int64 {
		switch {
		case start < 0:
			fail("%s[%d]: começa em %d ms", list, i, start)
		case start < previous:
			fail("%s[%d]: fora de ordem", list, i)
		case duration <= 0:
			fail("%s[%d]: duração de %d ms", list, i, duration)
		case start+duration > k.DurationMS:
			fail("%s[%d]: termina em %d ms, depois do fim da música (%d ms)", list, i, start+duration, k.DurationMS)
		}
		return start
	}
	note := func(list string, i int, n Note) {
		if n.Key < 0 || n.Key > 127 {
			fail("%s[%d]: tecla %d", list, i, n.Key)
		}
		if n.Velocity < 1 || n.Velocity > 127 {
			fail("%s[%d]: intensidade %d", list, i, n.Velocity)
		}
	}

	if k.Title == "" {
		fail("sem título")
	}
	if k.MelodyProgram < 0 || k.MelodyProgram > 128 {
		fail("instrumento da melodia %d", k.MelodyProgram)
	}
	at := int64(0)
	for i, t := range k.Tempos {
		if i == 0 && t.StartMS != 0 || t.StartMS < at || t.BPM <= 0 {
			fail("Tempos[%d]: %+v", i, t)
		}
		at = t.StartMS
	}

	at = 0
	for i, n := range k.Melody {
		start := n.StartMS
		at = span("Melody", i, at, start, n.DurationMS)
		note("Melody", i, n)
		if i > 0 && k.Melody[i-1].StartMS+k.Melody[i-1].DurationMS > start {
			fail("Melody[%d]: começa antes de a anterior acabar", i)
		}
		if n.Syllable < -1 || n.Syllable >= len(k.Lyrics) {
			fail("Melody[%d]: sílaba %d não existe", i, n.Syllable)
		}
	}
	at = 0
	for i, s := range k.Lyrics {
		at = span("Lyrics", i, at, s.StartMS, s.DurationMS)
		if s.Text == "" {
			fail("Lyrics[%d]: sem texto", i)
		}
	}
	at = 0
	for i, c := range k.Chords {
		at = span("Chords", i, at, c.StartMS, c.DurationMS)
		if c.Name == "" {
			fail("Chords[%d]: sem nome", i)
		}
	}
	at = 0
	for i, s := range k.Sections {
		at = span("Sections", i, at, s.StartMS, s.DurationMS)
	}

	for ti, t := range k.Tracks {
		list := fmt.Sprintf("Tracks[%d]", ti)
		if !t.Drums && (t.Program < 1 || t.Program > 128) {
			fail("%s: instrumento %d", list, t.Program)
		}
		at = 0
		for i, n := range t.Notes {
			at = span(list, i, at, n.StartMS, n.DurationMS)
			note(list, i, n)
		}
		at = 0
		for i, c := range t.Controls {
			if c.StartMS < at {
				fail("%s: controle %d fora de ordem", list, i)
			}
			at = c.StartMS
		}
	}
	return errors.Join(errs...)
}
