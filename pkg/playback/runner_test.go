package playback

import (
	"sync"
	"testing"
	"time"

	"pioke/pkg/model"
	"pioke/pkg/parser"
	"pioke/pkg/songfile"
	"pioke/pkg/synth"
	"pioke/pkg/ui"
)

// fakeRenderer is a minimal ui.Renderer that only counts how many times RenderTick was called, used
// to check that Start forwards the engine's events without needing a real TUI/GUI.
type fakeRenderer struct {
	mu    sync.Mutex
	ticks int
	last  ui.PlaybackEvent
}

func (f *fakeRenderer) Init() error                  { return nil }
func (f *fakeRenderer) DisplayHeader(*model.Karaoke) {}
func (f *fakeRenderer) Close() error                 { return nil }
func (f *fakeRenderer) RenderTick(e ui.PlaybackEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ticks++
	f.last = e
	return nil
}

func (f *fakeRenderer) tickCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ticks
}

func TestStartForwardsEventsAndStopStopsCleanly(t *testing.T) {
	s := parser.FromSong(&songfile.Song{
		Title:  "Test",
		Artist: "Tester",
		Timeline: []songfile.TimelineEvent{
			{TimeMS: 0, DurationMS: 50, Lyric: "la"},
		},
	})

	renderer := &fakeRenderer{}
	opts := Options{Timbre: synth.TimbreAdditive, SongFile: "songs/test.yaml"}
	session := Start(s, renderer, Stream(s, opts), opts)

	// Give the engine (10ms ticker) time to emit at least one event before stopping.
	time.Sleep(30 * time.Millisecond)
	session.Stop()

	select {
	case <-session.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("done did not close after stop()")
	}

	if renderer.tickCount() == 0 {
		t.Error("want at least one call to RenderTick before stop()")
	}
}

func TestStartWithoutRecordingDoesNotBlock(t *testing.T) {
	s := parser.FromSong(&songfile.Song{Title: "Empty"})

	renderer := &fakeRenderer{}
	opts := Options{Timbre: synth.TimbreAdditive, SongFile: "songs/empty.yaml"}
	session := Start(s, renderer, Stream(s, opts), opts)
	session.Stop()

	select {
	case <-session.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("done did not close after stop() on a song without a timeline")
	}
}

func (f *fakeRenderer) lastEvent() ui.PlaybackEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.last
}

func fastCountdown(t *testing.T) {
	old := countdownStep
	countdownStep = 60 * time.Millisecond
	t.Cleanup(func() { countdownStep = old })
}

func TestResumeCountsDown(t *testing.T) {
	fastCountdown(t)
	s := parser.FromSong(&songfile.Song{Title: "Pause", Timeline: []songfile.TimelineEvent{{DurationMS: 20000, Lyric: "la"}}})
	renderer := &fakeRenderer{}
	session := Start(s, renderer, synth.NewStream(nil), Options{})
	defer session.Stop()
	time.Sleep(50 * time.Millisecond)
	session.TogglePause()
	time.Sleep(30 * time.Millisecond)
	paused := renderer.lastEvent()

	session.TogglePause()
	for want := 3; want > 0; want-- {
		time.Sleep(countdownStep / 2)
		got := renderer.lastEvent()
		if got.Countdown != want || !got.Paused || got.Position != paused.Position || got.Song == nil {
			t.Errorf("countdown %d: %+v", want, got)
		}
		time.Sleep(countdownStep / 2)
	}
	time.Sleep(60 * time.Millisecond)
	if got := renderer.lastEvent(); got.Paused || got.Countdown != 0 || got.Position <= paused.Position {
		t.Errorf("it should be playing again: %+v", got)
	}
}

func TestToggleDuringCountdownKeepsPaused(t *testing.T) {
	fastCountdown(t)
	s := parser.FromSong(&songfile.Song{Title: "Pause", Timeline: []songfile.TimelineEvent{{DurationMS: 20000}}})
	renderer := &fakeRenderer{}
	session := Start(s, renderer, synth.NewStream(nil), Options{})
	defer session.Stop()
	time.Sleep(30 * time.Millisecond)
	session.TogglePause() // pause
	session.TogglePause() // starts the countdown
	time.Sleep(20 * time.Millisecond)
	session.TogglePause() // gives up
	time.Sleep(5 * countdownStep)
	if got := renderer.lastEvent(); !got.Paused || got.Countdown != 0 {
		t.Errorf("it should still be paused, without a countdown: %+v", got)
	}
}

func TestStopDuringCountdown(t *testing.T) {
	fastCountdown(t)
	s := parser.FromSong(&songfile.Song{Title: "Pause", Timeline: []songfile.TimelineEvent{{DurationMS: 20000}}})
	renderer := &fakeRenderer{}
	session := Start(s, renderer, synth.NewStream(nil), Options{})
	session.TogglePause()
	session.TogglePause()
	session.Stop()
	ticks := renderer.tickCount()
	time.Sleep(5 * countdownStep)
	if renderer.tickCount() != ticks || session.eng.State() != model.STOPPED {
		t.Error("the song played again after Stop")
	}
}

func TestTogglePauseFreezesAndResumes(t *testing.T) {
	fastCountdown(t)
	s := parser.FromSong(&songfile.Song{Title: "Pause", Timeline: []songfile.TimelineEvent{{DurationMS: 20000, ChordStr: "C", Lyric: "la"}}})
	renderer := &fakeRenderer{}
	opts := Options{Timbre: synth.TimbreAdditive}
	session := Start(s, renderer, Stream(s, opts), opts)
	defer session.Stop()

	time.Sleep(100 * time.Millisecond)
	session.TogglePause()
	time.Sleep(50 * time.Millisecond)
	paused := renderer.lastEvent()
	if !paused.Paused || paused.Song == nil {
		t.Fatalf("the screen was not told about the pause with the current lyrics: %+v", paused)
	}
	time.Sleep(200 * time.Millisecond)
	if got := renderer.lastEvent(); got.Position != paused.Position || !got.Paused {
		t.Errorf("the song moved during the pause: %+v", got)
	}

	session.TogglePause()
	time.Sleep(resumeCountdown*countdownStep + 100*time.Millisecond)
	if got := renderer.lastEvent(); got.Paused || got.Position < paused.Position {
		t.Errorf("it did not resume from the right point (%d): %+v", paused.Position, got)
	}
}

func TestStopWhilePaused(t *testing.T) {
	s := parser.FromSong(&songfile.Song{Title: "Pause", Timeline: []songfile.TimelineEvent{{DurationMS: 20000}}})
	opts := Options{Timbre: synth.TimbreAdditive}
	session := Start(s, &fakeRenderer{}, Stream(s, opts), opts)
	session.TogglePause()
	session.Stop()
	session.Stop()
	session.TogglePause() // after the end, it must not turn anything back on
	select {
	case <-session.Done():
	default:
		t.Error("Done should be closed after Stop")
	}
}

func TestRecordingOfInterruptedSong(t *testing.T) {
	s := parser.FromSong(&songfile.Song{Title: "Short", Timeline: []songfile.TimelineEvent{{DurationMS: 400, Syllables: []songfile.Syllable{
		{Text: "a", OffsetMS: 100, DurationMS: 100, Pitch: "C4"}, {Text: "b", OffsetMS: 200, DurationMS: 200, Pitch: "D4"},
	}}}})
	run := func(wait func(*Session)) *Session {
		session := Start(s, &fakeRenderer{}, synth.NewStream(nil), Options{})
		wait(session)
		session.Stop()
		session.recording = &Recording{Song: s} // no microphone in the test
		return session
	}
	if session := run(func(*Session) {}); session.HasSinging() || session.Recording() != nil {
		t.Error("stopped before the first note, there is nothing to score")
	}
	middle := run(func(session *Session) {
		for session.eng.Position() < 210 {
			time.Sleep(time.Millisecond)
		}
	})
	if middle.Recording() == nil || middle.stoppedAtMS < 210 || middle.stoppedAtMS >= 400 {
		t.Errorf("stopped halfway at %dms, it should be scored", middle.stoppedAtMS)
	}
	if end := run(func(session *Session) { <-session.Done() }); end.Recording() == nil || end.stoppedAtMS != 0 {
		t.Errorf("to the end: stopped at %dms", end.stoppedAtMS)
	}
}
