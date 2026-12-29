package gui

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"pioke/pkg/scoring"
)

const (
	notesTop    = 470
	notesBottom = 625
	notesPastMS = 2000 // how much of the song appears before and after the current moment
	notesNextMS = 4000
	noteH       = 10
)

// voicePoint is the pitch of the voice at a moment of the song.
type voicePoint struct {
	ms   int64
	midi float64
}

// noteLane shows the notes of the melody going by and, over them, the singer's voice.
type noteLane struct {
	notes    []scoring.ReferenceNote
	midis    []float64
	low, top float64 // visible pitch range
	voices   [][]int // indexes of the notes of each voice, never two at once (duets have more than one)
}

// laneStyle is how the lane looks; it changes with the settings.
type laneStyle struct {
	waves  bool
	inTune float64 // up to how many semitones from the note the voice is shown as in tune
}

func newNoteLane(notes []scoring.ReferenceNote) noteLane {
	lane := noteLane{notes: notes, low: math.Inf(1), top: math.Inf(-1)}
	for _, n := range notes {
		m := midiOf(n.FreqHz)
		lane.midis = append(lane.midis, m)
		lane.low, lane.top = min(lane.low, m), max(lane.top, m)
	}
	for i, n := range notes {
		v := 0
		for v < len(lane.voices) && notes[lane.voices[v][len(lane.voices[v])-1]].EndMS() > n.StartMS+50 {
			v++
		}
		if v == len(lane.voices) {
			lane.voices = append(lane.voices, nil)
		}
		lane.voices[v] = append(lane.voices[v], i)
	}
	lane.low -= 3
	lane.top += 3
	return lane
}

func midiOf(freqHz float64) float64 { return 69 + 12*math.Log2(freqHz/440) }

// target returns the pitch of the note sounding at ms or, in a rest, of the nearest one.
func (l noteLane) target(ms int64) float64 {
	best, distance := 0.0, int64(math.MaxInt64)
	for i, n := range l.notes {
		if d := max(n.StartMS-ms, ms-n.EndMS(), 0); d < distance {
			best, distance = l.midis[i], d
		}
	}
	return best
}

// place puts the voice in the octave nearest to the expected note: each person sings in their own.
// inTune tells whether it is less than tolerance semitones from the note.
func (l noteLane) place(p voicePoint, tolerance float64) (midi float64, inTune bool) {
	target := l.target(p.ms)
	diff := p.midi - target
	diff -= 12 * math.Round(diff/12)
	return target + diff, math.Abs(diff) <= tolerance
}

func (l noteLane) y(midi float64) float32 {
	midi = min(max(midi, l.low), l.top)
	return float32(notesBottom - (midi-l.low)/(l.top-l.low)*(notesBottom-notesTop))
}

func laneX(ms, posMS int64) float32 {
	return sidePadding + float32(ms-posMS+notesPastMS)*(screenWidth-2*sidePadding)/(notesPastMS+notesNextMS)
}

func (l noteLane) draw(screen *ebiten.Image, posMS int64, voice []voicePoint, style laneStyle) {
	if len(l.notes) == 0 {
		return
	}
	if style.waves {
		l.drawWaves(screen, posMS)
	} else {
		l.drawBars(screen, posMS)
	}
	now := laneX(posMS, posMS)
	vector.StrokeLine(screen, now, notesTop-8, now, notesBottom+8, 2, ColorProgressTrack, false)
	var lastX, lastY float32
	var lastMS int64 = math.MinInt64 / 2
	for _, p := range voice {
		if p.ms < posMS-notesPastMS || p.ms > posMS {
			continue
		}
		midi, inTune := l.place(p, style.inTune)
		col := ColorWeak
		if inTune {
			col = ColorGood
		}
		x, y := laneX(p.ms, posMS), l.y(midi)
		if style.waves && p.ms-lastMS < 200 && math.Abs(float64(y-lastY)) < 40 {
			vector.StrokeLine(screen, lastX, lastY, x, y, 6, col, true)
		}
		radius := float32(5)
		if style.waves {
			radius = 3
		}
		vector.FillCircle(screen, x, y, radius, col, true)
		lastX, lastY, lastMS = x, y, p.ms
	}
}

func (l noteLane) drawBars(screen *ebiten.Image, posMS int64) {
	for i, n := range l.notes {
		start, end := max(n.StartMS, posMS-notesPastMS), min(n.EndMS(), posMS+notesNextMS)
		if start >= end {
			continue
		}
		var col color.Color = ColorUpcoming
		if n.StartMS <= posMS && posMS < n.EndMS() {
			col = ColorCurrent
		}
		x := laneX(start, posMS)
		vector.FillRect(screen, x, l.y(l.midis[i])-noteH/2, max(laneX(end, posMS)-x-3, 2), noteH, col, false)
	}
}
