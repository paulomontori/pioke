package playback

import (
	"testing"
	"time"
)

// play simulates observations every 10ms: the recording runs with the clock and the audio follows
// audioAt.
func play(durationMS int64, audioAt func(ms int64) int64) lateStart {
	var l lateStart
	start := time.Now()
	for ms := int64(0); ms < durationMS; ms += 10 {
		l.observe(start.Add(time.Duration(ms)*time.Millisecond), audioAt(ms), ms)
	}
	return l
}

func TestLateStart(t *testing.T) {
	blocks := func(ms int64) int64 { return ms / 15 * 15 } // the audio advances in blocks of 15ms

	if l := play(5000, func(ms int64) int64 { return blocks(ms) + 46 }); l.found {
		t.Errorf("a normal start was treated as late: %+v", l)
	}

	late := func(ms int64) int64 { return 46 + blocks(max(0, ms-1900)) }
	if l := play(5000, late); !l.found || l.offsetMS < 1900 || l.offsetMS > 1930 {
		t.Errorf("sound started at 1900ms, detected %+v", l)
	}

	// An audio glitch in the middle of the song is not its start.
	glitch := func(ms int64) int64 { return blocks(min(ms, max(2000, ms-400))) }
	if l := play(5000, glitch); l.found {
		t.Errorf("a glitch in the middle of the song was treated as the start: %+v", l)
	}
}

func TestPauseAtTheBeginningIsNotLateStart(t *testing.T) {
	var l lateStart
	start := time.Now()
	l.observe(start, 0, 0)
	l.observe(start.Add(100*time.Millisecond), 100, 100)
	l.pause()
	l.observe(start.Add(5*time.Second), 100, 100)
	l.observe(start.Add(5*time.Second+15*time.Millisecond), 115, 115)
	if l.found {
		t.Errorf("a pause was treated as a delay: %+v", l)
	}
}
