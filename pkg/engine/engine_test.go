package engine

import (
	"testing"
	"time"
)

func TestEnginePlayback(t *testing.T) {
	eng := NewEngine(2050)

	if eng.State() != STOPPED {
		t.Errorf("want initial state STOPPED, got %v", eng.State())
	}

	eng.Play()
	if eng.State() != PLAYING {
		t.Errorf("want state PLAYING after Play, got %v", eng.State())
	}

	last := int64(-1)
	timeout := time.After(300 * time.Millisecond)
	for last < 50 {
		select {
		case ev := <-eng.Events():
			if ev.CurrentTimeMS < last || ev.State != PLAYING {
				t.Fatalf("unexpected event after %d ms: %+v", last, ev)
			}
			last = ev.CurrentTimeMS
		case <-timeout:
			t.Fatalf("the position stopped at %d ms", last)
		}
	}

	eng.Pause()
	if eng.State() != PAUSED {
		t.Errorf("want state PAUSED after Pause, got %v", eng.State())
	}

	eng.Stop()
	if eng.State() != STOPPED {
		t.Errorf("want state STOPPED after Stop, got %v", eng.State())
	}
	if eng.Position() != 0 {
		t.Errorf("want position 0 after Stop, got %v", eng.Position())
	}
}

func TestEngineSeek(t *testing.T) {
	eng := NewEngine(0)

	eng.SeekTo(1500)
	if eng.Position() != 1500 {
		t.Errorf("want position 1500ms after SeekTo, got %v", eng.Position())
	}
}

const longSong = 5000 // duration, in ms

func TestEnginePauseAndResume(t *testing.T) {
	eng := NewEngine(longSong)
	events := eng.Events()
	eng.Play()
	time.Sleep(40 * time.Millisecond)
	eng.Pause()
	paused := eng.Position()
	time.Sleep(60 * time.Millisecond)
	if got := eng.Position(); got != paused {
		t.Errorf("the position moved during the pause: %d -> %d", paused, got)
	}

	eng.Play()
	time.Sleep(40 * time.Millisecond)
	if got := eng.Position(); got <= paused || got > paused+55 {
		t.Errorf("position after resuming = %d, want a little over %d", got, paused)
	}
	eng.Stop()

	var last int64
	for ev := range events { // it ends because Stop closes the channel
		if ev.CurrentTimeMS < last {
			t.Errorf("time went back: %d after %d", ev.CurrentTimeMS, last)
		}
		last = ev.CurrentTimeMS
	}
}

func TestEngineStopWhilePausedClosesEvents(t *testing.T) {
	eng := NewEngine(longSong)
	eng.Play()
	eng.Pause()
	eng.Stop()
	eng.Stop() // repeating it must not panic
	for range eng.Events() {
	}
}

func TestEnginePlayAgainAfterStop(t *testing.T) {
	eng := NewEngine(longSong)
	eng.Play()
	eng.Stop()
	eng.Play()
	if _, ok := <-eng.Events(); !ok {
		t.Error("want events when playing again")
	}
	eng.Stop()
}

// Stop must not block even if nobody is reading the events.
func TestEngineStopWithFullEventBuffer(t *testing.T) {
	eng := NewEngine(longSong)
	eng.Play()
	time.Sleep(1200 * time.Millisecond)
	done := make(chan struct{})
	go func() { eng.Stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Stop blocked with the event channel full")
	}
}

func TestEngineSeekWhilePlaying(t *testing.T) {
	eng := NewEngine(longSong)
	eng.Play()
	eng.SeekTo(2000)
	time.Sleep(40 * time.Millisecond)
	if got := eng.Position(); got < 2000 {
		t.Errorf("position = %d, want from 2000 on", got)
	}
	eng.Stop()
}

func TestEngineFollowsClock(t *testing.T) {
	// Audio that started 200ms late and runs 10% slower than the system clock.
	start := time.Now()
	audio := func() int64 { return max(0, (time.Since(start).Milliseconds()-200)*9/10) }
	eng := NewEngine(longSong)
	eng.SetClock(func() (int64, bool) { return audio(), true })
	eng.Play()

	var last int64
	for ev := range eng.Events() {
		if ev.CurrentTimeMS < last {
			t.Fatalf("time went back: %d after %d", ev.CurrentTimeMS, last)
		}
		last = ev.CurrentTimeMS
		if last > 1500 {
			break
		}
	}
	if diff := eng.Position() - audio(); diff < -60 || diff > 60 {
		t.Errorf("lyrics %dms away from the audio", diff)
	}
	eng.Stop()
}

func TestEngineKeepsGoingWithoutClockReference(t *testing.T) {
	eng := NewEngine(longSong)
	eng.SetClock(func() (int64, bool) { return 0, false })
	eng.Play()
	time.Sleep(100 * time.Millisecond)
	if eng.Position() < 50 {
		t.Errorf("the position stopped at %dms without an audio reference", eng.Position())
	}
	eng.Stop()
}

// An audio device that opens but never plays must not freeze the lyrics.
func TestEngineIgnoresStalledClock(t *testing.T) {
	eng := NewEngine(longSong)
	eng.SetClock(func() (int64, bool) { return 0, true })
	eng.Play()
	defer eng.Stop()
	go func() {
		for range eng.Events() {
		}
	}()
	time.Sleep(2 * time.Second)
	if got := eng.Position(); got > maxDriftMS+100 {
		t.Errorf("it should wait for the audio to start, but it is already at %dms", got)
	}
	time.Sleep(2 * time.Second)
	if got := eng.Position(); got < 700 {
		t.Errorf("lyrics frozen at %dms with the audio stuck", got)
	}
}
