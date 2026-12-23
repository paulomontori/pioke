// Package songfile descreve os arquivos de música em JSON e YAML do PioKe.
//
// Por enquanto Song também é o modelo que som, tela e nota usam; eles estão migrando para
// model.Karaoke (ver docs/plano-formato-interno.md).
package songfile

import (
	"strings"
	"time"
)

// Song é o conteúdo de um arquivo de música em JSON ou YAML
type Song struct {
	Metadata Metadata        `json:"metadata" yaml:"metadata"`
	Title    string          `json:"title,omitempty" yaml:"title,omitempty"`
	Artist   string          `json:"artist,omitempty" yaml:"artist,omitempty"`
	BPM      int             `json:"bpm,omitempty" yaml:"bpm,omitempty"`
	Key      string          `json:"key,omitempty" yaml:"key,omitempty"`
	TimeSig  string          `json:"time_signature,omitempty" yaml:"time_signature,omitempty"`
	Timeline []TimelineEvent `json:"timeline" yaml:"timeline"`
}

// DefaultEventDurationMS é a duração assumida para um evento que não informa DurationMS.
const DefaultEventDurationMS = 2000

// TotalDurationMS retorna o instante em que o último evento da música termina, ou 0 se a música
// for nil ou não tiver eventos.
func (s *Song) TotalDurationMS() int64 {
	if s == nil || len(s.Timeline) == 0 {
		return 0
	}
	last := s.Timeline[len(s.Timeline)-1]
	dur := last.DurationMS
	if dur <= 0 {
		dur = DefaultEventDurationMS
	}
	return last.TimeMS + dur
}

// FirstLyricMS retorna quando a letra começa; ok é false numa música sem letra.
func (s *Song) FirstLyricMS() (ms int64, ok bool) {
	for _, ev := range s.Timeline {
		for _, syl := range ev.Syllables {
			if strings.TrimSpace(syl.Text) != "" {
				return ev.TimeMS + syl.OffsetMS, true
			}
		}
		lyric := ev.Lyric
		if lyric == "" && ev.Lyrics != nil {
			lyric = ev.Lyrics.Text
		}
		// Um marcador como "[INTRO]" não é letra.
		if lyric = strings.TrimSpace(lyric); lyric != "" && !strings.HasPrefix(lyric, "[") {
			return ev.TimeMS, true
		}
	}
	return 0, false
}

// Metadata armazena as informações gerais sobre a música
type Metadata struct {
	Title   string `json:"title,omitempty" yaml:"title,omitempty"`
	Artist  string `json:"artist,omitempty" yaml:"artist,omitempty"`
	BPM     int    `json:"bpm,omitempty" yaml:"bpm,omitempty"`
	Key     string `json:"key,omitempty" yaml:"key,omitempty"`
	TimeSig string `json:"time_signature,omitempty" yaml:"time_signature,omitempty"`
}

// TimelineEvent representa um evento sincronizado na linha do tempo
type TimelineEvent struct {
	Timestamp    string        `json:"timestamp,omitempty" yaml:"timestamp,omitempty"` // ex: "01:23.45"
	TimeMS       int64         `json:"time_ms,omitempty" yaml:"time_ms,omitempty"`     // tempo em ms
	DurationMS   int64         `json:"duration_ms,omitempty" yaml:"duration_ms,omitempty"`
	Duration     time.Duration `json:"-" yaml:"-"`
	Lyric        string        `json:"lyric,omitempty" yaml:"lyric,omitempty"`
	ChordStr     string        `json:"chord,omitempty" yaml:"chord,omitempty"`
	Lyrics       *LyricLine    `json:"lyrics,omitempty" yaml:"lyrics,omitempty"`
	Chord        *ChordEvent   `json:"chord_obj,omitempty" yaml:"chord_obj,omitempty"`
	Velocity     int           `json:"velocity,omitempty" yaml:"velocity,omitempty"`
	Articulation string        `json:"articulation,omitempty" yaml:"articulation,omitempty"`
	Syllables    []Syllable    `json:"syllables,omitempty" yaml:"syllables,omitempty"`
	// Accompaniment lista notas de outras vozes simultâneas (ex: baixo de uma partitura de
	// violão) que soam junto com Syllables — mesma base de tempo (offset relativo ao início do
	// evento), mas sem letra. Preenchido só pelo parser de MusicXML com mais de uma voz.
	Accompaniment []Syllable `json:"accompaniment,omitempty" yaml:"accompaniment,omitempty"`
}

// Syllable representa uma sílaba cantada com propriedades avançadas
type Syllable struct {
	Text       string `json:"text" yaml:"text"`
	OffsetMS   int64  `json:"offset_ms" yaml:"offset_ms"`
	DurationMS int64  `json:"duration_ms" yaml:"duration_ms"`
	Pitch      string `json:"pitch,omitempty" yaml:"pitch,omitempty"`
	// Tied indica que esta é a continuação da nota anterior (ligadura que atravessa a barra de
	// compasso): o som segue sem novo ataque e as duas contam como uma nota só.
	Tied bool `json:"tied,omitempty" yaml:"tied,omitempty"`

	// Program é o instrumento General MIDI (1 a 128) que toca a nota; 0 = não informado.
	Program int `json:"program,omitempty" yaml:"program,omitempty"`
	// Velocity é a intensidade da nota (1 a 127); 0 = não informada.
	Velocity int `json:"velocity,omitempty" yaml:"velocity,omitempty"`
	// Drum é a peça de percussão General MIDI (ex: 38 = caixa) de uma nota sem altura; 0 = nota comum.
	Drum int `json:"drum,omitempty" yaml:"drum,omitempty"`
}

// LyricLine representa uma linha ou palavra da letra e seu tempo
type LyricLine struct {
	Text      string `json:"text" yaml:"text"`
	Syllables []Word `json:"syllables,omitempty" yaml:"syllables,omitempty"`
}

// Word para sincronização detalhada de karaokê
type Word struct {
	Text      string `json:"text" yaml:"text"`
	Timestamp string `json:"timestamp" yaml:"timestamp"`
}

// ChordEvent representa a execução de um acorde
type ChordEvent struct {
	Name     string `json:"name" yaml:"name"`         // ex: "Cmaj7", "Am"
	Duration string `json:"duration" yaml:"duration"` // ex: "1b" (1 beat), "2s" (2 seconds)
}
