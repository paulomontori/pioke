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
	peakWarmUpMS   = 300 // antes de cada trecho, para pegar também o que já vinha soando
	peakBinMS      = 100
	peakSustainMS  = 800 // quanto uma nota longa ainda pesa: a maioria dos instrumentos decai
	peakSustaining = 0.5
)

// estimatePeak prevê o pico da música sem gerá-la inteira: gera só os trechos em que mais notas fortes
// coincidem. O volume da música depende do pico, e sem ele não daria para começar a tocar antes do fim.
func (p *realPlan) estimatePeak() (float64, error) {
	peak := 0.0
	for _, at := range p.loudestWindows() {
		from := max(at-peakWarmUpMS, 0)
		w := p.window(from, at+peakWindowMS)
		r, err := w.renderer()
		if err != nil {
			return 0, err
		}
		left, right := make([]float32, sampleAt(at+peakWindowMS-from)), make([]float32, sampleAt(at+peakWindowMS-from))
		r.next(left, right)
		for i := range left {
			peak = max(peak, math.Abs(float64(left[i])), math.Abs(float64(right[i])))
		}
	}
	return peak, nil
}

// loudestWindows retorna o início dos trechos com mais som, do mais cheio para o menos.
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

// trackLevel acompanha volume e expressão de uma faixa ao longo da música.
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

// window recorta um trecho da música, com os controles já no estado em que estariam nele.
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
