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
	notesPastMS = 2000 // quanto da música aparece antes e depois do instante atual
	notesNextMS = 4000
	noteH       = 10

	// inTuneSemitones é a distância até a nota em que a voz aparece como afinada.
	inTuneSemitones = 0.8
)

// voicePoint é a altura da voz em um instante da música.
type voicePoint struct {
	ms   int64
	midi float64
}

// noteLane mostra as notas da melodia passando e, sobre elas, a voz de quem canta.
type noteLane struct {
	notes    []scoring.ReferenceNote
	midis    []float64
	low, top float64 // faixa de alturas visível
}

func newNoteLane(notes []scoring.ReferenceNote) noteLane {
	lane := noteLane{notes: notes, low: math.Inf(1), top: math.Inf(-1)}
	for _, n := range notes {
		m := midiOf(n.FreqHz)
		lane.midis = append(lane.midis, m)
		lane.low, lane.top = min(lane.low, m), max(lane.top, m)
	}
	lane.low -= 3
	lane.top += 3
	return lane
}

func midiOf(freqHz float64) float64 { return 69 + 12*math.Log2(freqHz/440) }

// target retorna a altura da nota que soa em ms ou, numa pausa, da mais próxima.
func (l noteLane) target(ms int64) float64 {
	best, distance := 0.0, int64(math.MaxInt64)
	for i, n := range l.notes {
		if d := max(n.StartMS-ms, ms-n.EndMS(), 0); d < distance {
			best, distance = l.midis[i], d
		}
	}
	return best
}

// place põe a voz na oitava mais próxima da nota esperada: cada um canta na sua. inTune diz se ela está
// afinada.
func (l noteLane) place(p voicePoint) (midi float64, inTune bool) {
	target := l.target(p.ms)
	diff := p.midi - target
	diff -= 12 * math.Round(diff/12)
	return target + diff, math.Abs(diff) <= inTuneSemitones
}

func (l noteLane) y(midi float64) float32 {
	midi = min(max(midi, l.low), l.top)
	return float32(notesBottom - (midi-l.low)/(l.top-l.low)*(notesBottom-notesTop))
}

func laneX(ms, posMS int64) float32 {
	return sidePadding + float32(ms-posMS+notesPastMS)*(screenWidth-2*sidePadding)/(notesPastMS+notesNextMS)
}

func (l noteLane) draw(screen *ebiten.Image, posMS int64, voice []voicePoint) {
	if len(l.notes) == 0 {
		return
	}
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
	now := laneX(posMS, posMS)
	vector.StrokeLine(screen, now, notesTop-8, now, notesBottom+8, 2, ColorProgressTrack, false)
	for _, p := range voice {
		if p.ms < posMS-notesPastMS || p.ms > posMS {
			continue
		}
		midi, inTune := l.place(p)
		col := ColorWeak
		if inTune {
			col = ColorGood
		}
		vector.FillCircle(screen, laneX(p.ms, posMS), l.y(midi), 5, col, true)
	}
}
