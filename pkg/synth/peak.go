package synth

import (
	"cmp"
	"math"
	"slices"

	"pioke/pkg/model"
)

const (
	peakWindows    = 5
	peakWindowMS   = 900
	peakWarmUpMS   = 300 // before each part, to also catch what was already sounding
	peakBinMS      = 100
	peakSustainMS  = 800 // how long a long note still counts: most instruments decay
	peakSustaining = 0.5
)

// estimatePeak predicts the peak of the song without generating all of it: it only generates the
// parts where the most loud notes coincide. The volume of the song depends on the peak, and without
// it playback could not start before the end.
func (p *realPlan) estimatePeak() (float64, error) {
	peak := 0.0
	for _, at := range p.loudestWindows() {
		left, right, err := p.excerpt(at, peakWindowMS)
		if err != nil {
			return 0, err
		}
		for i := range left {
			peak = max(peak, math.Abs(float64(left[i])), math.Abs(float64(right[i])))
		}
	}
	return peak, nil
}

// excerpt generates only a part of the song, with a little of what comes before it.
func (p *realPlan) excerpt(at, durationMS int64) (left, right []float32, err error) {
	from := max(at-peakWarmUpMS, 0)
	r, err := p.window(from, at+durationMS).renderer()
	if err != nil {
		return nil, nil, err
	}
	size := sampleAt(at + durationMS - from)
	left, right = make([]float32, size), make([]float32, size)
	r.next(left, right)
	return left, right, nil
}

// loudestWindows returns the start of the parts with the most sound, from the fullest to the least.
func (p *realPlan) loudestWindows() []int64 {
	bins := make([]float64, p.endMS/peakBinMS+1)
	levels := make([]trackLevel, len(p.mixers))
	for i := range levels {
		levels[i] = trackLevel{controls: p.mixers[i].controls}
	}
	notes := slices.Clone(p.notes)
	slices.SortStableFunc(notes, func(a, b realNote) int { return cmp.Compare(a.startMS, b.startMS) })
	for _, n := range notes {
		v := float64(n.velocity) / 127 * levels[n.mixer].at(n.startMS)
		if n.drum {
			v *= drumGain
		}
		v *= v
		first := n.startMS / peakBinMS
		if first < 0 || first >= int64(len(bins)) {
			continue
		}
		bins[first] += v
		if !n.drum {
			for b := first + 1; b <= min(n.endMS, n.startMS+peakSustainMS)/peakBinMS && b < int64(len(bins)); b++ {
				bins[b] += v * peakSustaining
			}
		}
	}
	order := make([]int, len(bins))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(bins[b], bins[a]) })
	var windows []int64
	for _, b := range order {
		at := max(int64(b)*peakBinMS-peakWindowMS/3, 0)
		if bins[b] == 0 || len(windows) == peakWindows {
			break
		}
		if !slices.ContainsFunc(windows, func(w int64) bool { return abs64(w-at) < peakWindowMS }) {
			windows = append(windows, at)
		}
	}
	return windows
}

// trackLevel follows a track's volume and expression over the song.
type trackLevel struct {
	controls           []model.Control
	started            bool
	volume, expression int
}

func (l *trackLevel) at(ms int64) float64 {
	if !l.started {
		l.started, l.volume, l.expression = true, defaultTrackVolume, 127
	}
	for len(l.controls) > 0 && l.controls[0].StartMS <= ms {
		switch c := l.controls[0]; c.Kind {
		case model.Volume:
			l.volume = c.Value
		case model.Expression:
			l.expression = c.Value
		}
		l.controls = l.controls[1:]
	}
	return float64(l.volume) / defaultTrackVolume * float64(l.expression) / 127
}

// window cuts out a part of the song, with the controls already in the state they would be in
// there.
func (p *realPlan) window(from, to int64) *realPlan {
	w := *p
	w.endMS = to - from
	w.notes = nil
	for _, n := range p.notes {
		if n.endMS > from && n.startMS < to {
			n.startMS, n.endMS = max(n.startMS-from, 0), n.endMS-from
			w.notes = append(w.notes, n)
		}
	}
	w.mixers = slices.Clone(p.mixers)
	for i := range w.mixers {
		var controls []model.Control
		for _, c := range w.mixers[i].controls {
			if c.StartMS >= to {
				break
			}
			c.StartMS = max(c.StartMS-from, 0)
			controls = append(controls, c)
		}
		w.mixers[i].controls = controls
	}
	return &w
}

func abs64(v int64) int64 { return max(v, -v) }
