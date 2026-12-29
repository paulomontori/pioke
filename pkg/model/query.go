package model

import (
	"math"
	"sort"
	"strings"
)

// EndMS returns when the note ends.
func (n Note) EndMS() int64 { return n.StartMS + n.DurationMS }

// EndMS returns when the syllable ends.
func (s Syllable) EndMS() int64 { return s.StartMS + s.DurationMS }

// BPM returns the tempo at the start of the song, for display, or 0 if it is not known.
func (k *Karaoke) BPM() int {
	if len(k.Tempos) == 0 {
		return 0
	}
	return int(math.Round(k.Tempos[0].BPM))
}

// FirstLyricMS returns when the lyrics start; ok is false for a song without lyrics.
func (k *Karaoke) FirstLyricMS() (ms int64, ok bool) {
	for _, s := range k.Lyrics {
		if strings.TrimSpace(s.Text) != "" {
			return s.StartMS, true
		}
	}
	return 0, false
}

// ChordAt returns the last chord that started by ms, or "" before the first.
func (k *Karaoke) ChordAt(ms int64) string {
	i := sort.Search(len(k.Chords), func(i int) bool { return k.Chords[i].StartMS > ms })
	if i == 0 {
		return ""
	}
	return k.Chords[i-1].Name
}
