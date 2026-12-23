package model

import (
	"math"
	"sort"
	"strings"
)

// EndMS retorna quando a nota acaba.
func (n Note) EndMS() int64 { return n.StartMS + n.DurationMS }

// EndMS retorna quando a sílaba acaba.
func (s Syllable) EndMS() int64 { return s.StartMS + s.DurationMS }

// BPM retorna o andamento do começo da música, para exibição, ou 0 se ele não é conhecido.
func (k *Karaoke) BPM() int {
	if len(k.Tempos) == 0 {
		return 0
	}
	return int(math.Round(k.Tempos[0].BPM))
}

// FirstLyricMS retorna quando a letra começa; ok é false numa música sem letra.
func (k *Karaoke) FirstLyricMS() (ms int64, ok bool) {
	for _, s := range k.Lyrics {
		if strings.TrimSpace(s.Text) != "" {
			return s.StartMS, true
		}
	}
	return 0, false
}

// ChordAt retorna a última cifra que começou até ms, ou "" antes da primeira.
func (k *Karaoke) ChordAt(ms int64) string {
	i := sort.Search(len(k.Chords), func(i int) bool { return k.Chords[i].StartMS > ms })
	if i == 0 {
		return ""
	}
	return k.Chords[i-1].Name
}
