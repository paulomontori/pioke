package gui

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	waveStepMS = 16  // how often the curve is computed
	waveGapMS  = 350 // a rest longer than this separates two waves
	waveBendMS = 90  // up to how long before and after a note change the curve rises or falls
	waveThick  = 15  // in the middle of the note, in pixels
	waveThin   = 3   // between the notes
)

// wave is a wave: consecutive notes of a voice, without a long rest between them.
type wave struct {
	lane  *noteLane
	notes []int
}

// waves splits the notes of each voice into the waves that appear between from and to.
func (l *noteLane) waves(from, to int64) []wave {
	var out []wave
	for _, voice := range l.voices {
		start := 0
		for i := range voice {
			if i+1 < len(voice) && l.notes[voice[i+1]].StartMS-l.notes[voice[i]].EndMS() <= waveGapMS {
				continue
			}
			w := wave{l, voice[start : i+1]}
			if a, b := w.span(); a < to && b > from {
				out = append(out, w)
			}
			start = i + 1
		}
	}
	return out
}

func (w wave) span() (from, to int64) {
	return w.lane.notes[w.notes[0]].StartMS, w.lane.notes[w.notes[len(w.notes)-1]].EndMS()
}

// at returns the pitch and thickness of the wave at ms. In the middle of each note the pitch is the
// note's own; near a change, the curve goes from one to the other.
func (w wave) at(ms int64) (midi, thick float64) {
	i := 0
	for i+1 < len(w.notes) && ms >= w.border(i) {
		i++
	}
	n := w.lane.notes[w.notes[i]]
	midi = w.lane.midis[w.notes[i]]
	bend := func(border int64, a, b int) {
		reach := min(waveBendMS, w.lane.notes[w.notes[a]].DurationMS/2, w.lane.notes[w.notes[b]].DurationMS/2)
		reach += max(w.lane.notes[w.notes[b]].StartMS-w.lane.notes[w.notes[a]].EndMS(), 0) / 2
		if d := ms - border; reach > 0 && d > -reach && d < reach {
			t := (float64(d)/float64(reach) + 1) / 2
			t = t * t * (3 - 2*t)
			midi = w.lane.midis[w.notes[a]]*(1-t) + w.lane.midis[w.notes[b]]*t
		}
	}
	if i > 0 {
		bend(w.border(i-1), i-1, i)
	}
	if i+1 < len(w.notes) {
		bend(w.border(i), i, i+1)
	}
	inside := min(max(float64(ms-n.StartMS)/float64(max(n.DurationMS, 1)), 0), 1)
	return midi, waveThin + (waveThick-waveThin)*math.Sqrt(math.Sin(math.Pi*inside))
}

// border is the moment when the wave goes from note i to the next.
func (w wave) border(i int) int64 {
	return (w.lane.notes[w.notes[i]].EndMS() + w.lane.notes[w.notes[i+1]].StartMS) / 2
}

func (l *noteLane) drawWaves(screen *ebiten.Image, posMS int64) {
	first, last := posMS-notesPastMS, posMS+notesNextMS
	for _, w := range l.waves(first, last) {
		from, to := w.span()
		from, to = max(from, first), min(to, last)
		current := from // how far the current note goes
		for _, i := range w.notes {
			if n := l.notes[i]; n.StartMS <= posMS && posMS < n.EndMS() {
				current = min(n.EndMS(), to)
			}
		}
		w.fill(screen, posMS, from, to, 2.4, color.RGBA{R: 0, G: 22, B: 26, A: 40})
		w.fill(screen, posMS, max(from, current, posMS), to, 1, ColorUpcoming)
		w.fill(screen, posMS, max(from, posMS), current, 1, ColorCurrent)
		w.fill(screen, posMS, from, min(to, posMS), 1, ColorProgressFill)
	}
}

// fill paints the stretch between from and to, with the thickness multiplied by scale.
func (w wave) fill(screen *ebiten.Image, posMS, from, to int64, scale float64, col color.Color) {
	if from >= to {
		return
	}
	var path vector.Path
	var below [][2]float32
	add := func(ms int64) {
		midi, thick := w.at(ms)
		x, y, half := laneX(ms, posMS), w.lane.y(midi), float32(thick*scale/2)
		if len(below) == 0 {
			path.MoveTo(x, y-half)
		} else {
			path.LineTo(x, y-half)
		}
		below = append(below, [2]float32{x, y + half})
	}
	add(from)
	for ms := (from/waveStepMS + 1) * waveStepMS; ms < to; ms += waveStepMS { // multiples: the curve does not shake as it moves
		add(ms)
	}
	add(to)
	for i := len(below) - 1; i >= 0; i-- {
		path.LineTo(below[i][0], below[i][1])
	}
	path.Close()
	op := &vector.DrawPathOptions{AntiAlias: true}
	op.ColorScale.ScaleWithColor(col)
	vector.FillPath(screen, &path, nil, op)
}
