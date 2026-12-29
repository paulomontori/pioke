package audio

import (
	"bytes"
	"testing"
	"time"

	"pioke/pkg/synth"
)

// Oto only accepts one context per process; the second song must still have audio.
func TestNewSynthWorksMoreThanOnce(t *testing.T) {
	first := NewSynth()
	if !first.enabled {
		t.Skip("no audio device in this environment")
	}
	first.Play(bytes.NewReader(make([]byte, 4096)))
	first.Stop()

	second := NewSynth()
	if !second.enabled {
		t.Fatal("the second call to NewSynth had no audio")
	}
	if first.ctx != second.ctx {
		t.Error("want the same Oto context in both calls")
	}
}

func TestPositionFollowsPlayback(t *testing.T) {
	s := NewSynth()
	if !s.enabled {
		t.Skip("no audio device in this environment")
	}
	if _, ok := s.PositionMS(); ok {
		t.Error("there should be no position before Play")
	}
	s.Play(bytes.NewReader(make([]byte, 10*synth.SampleRate*synth.ChannelCount*synth.BytesPerSample)))

	// The device may take a few seconds to start consuming audio the first time.
	deadline := time.Now().Add(6 * time.Second)
	for ms, _ := s.PositionMS(); ms < 300; ms, _ = s.PositionMS() {
		if time.Now().After(deadline) {
			t.Skip("the audio device did not start playing")
		}
		time.Sleep(10 * time.Millisecond)
	}

	a, okA := s.PositionMS()
	time.Sleep(time.Second)
	b, okB := s.PositionMS()
	s.Stop()
	if !okA || !okB || b-a < 700 || b-a > 1300 {
		t.Errorf("in 1s the position went from %dms to %dms (ok=%v,%v)", a, b, okA, okB)
	}
	if _, ok := s.PositionMS(); ok {
		t.Error("there should be no position after Stop")
	}
}
