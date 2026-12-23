package synth

import (
	"sync"

	"pioke/pkg/songfile"
)

// CountClick é a batida que acompanha cada número das contagens: baquetas, como o baterista que conta antes
// de a banda entrar.
var CountClick = sync.OnceValue(func() []byte {
	const sideStick = 37
	s := &songfile.Song{Timeline: []songfile.TimelineEvent{{DurationMS: 150, Accompaniment: []songfile.Syllable{{Drum: sideStick, DurationMS: 100, Velocity: 110}}}}}
	if pcm, err := renderReal(s, false); err == nil {
		return pcm
	}
	// Sem as amostras, uma nota curta e aguda.
	return RenderSequence([]Segment{{Freqs: []float64{1760}, DurationMS: 60}})
})
