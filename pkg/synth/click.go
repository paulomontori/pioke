package synth

import (
	"sync"

	"pioke/pkg/model"
)

// CountClick é a batida que acompanha cada número das contagens: baquetas, como o baterista que conta antes
// de a banda entrar.
var CountClick = sync.OnceValue(func() []byte {
	const sideStick = 37
	s := &model.Karaoke{DurationMS: 150, Tracks: []model.Track{{Drums: true, Notes: []model.Note{{Key: sideStick, DurationMS: 100, Velocity: 110}}}}}
	st := newStream()
	if err := st.renderReal(s, 0); err == nil {
		return st.Bytes()
	}
	// Sem as amostras, uma nota curta e aguda.
	return RenderSequence([]Segment{{Freqs: []float64{1760}, DurationMS: 60}})
})
