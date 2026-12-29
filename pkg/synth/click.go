package synth

import (
	"sync"

	"pioke/pkg/model"
)

// CountClick is the beat that goes with each number of the countdowns: drumsticks, like the drummer
// who counts in before the band starts.
var CountClick = sync.OnceValue(func() []byte {
	const sideStick = 37
	s := &model.Karaoke{DurationMS: 150, Tracks: []model.Track{{Drums: true, Notes: []model.Note{{Key: sideStick, DurationMS: 100, Velocity: 110}}}}}
	st := newStream()
	if err := st.renderReal(s, 0); err == nil {
		return st.Bytes()
	}
	// Without the samples, a short, high note.
	return RenderSequence([]Segment{{Freqs: []float64{1760}, DurationMS: 60}})
})
