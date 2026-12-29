package engine

import (
	"sync"
	"time"

	"pioke/pkg/model"
)

// Re-exports the states defined in model, for convenience
const (
	STOPPED = model.STOPPED
	PLAYING = model.PLAYING
	PAUSED  = model.PAUSED
)

// tickInterval is how often the engine emits events.
const tickInterval = 10 * time.Millisecond

// Engine manages the life cycle and real time of a song's playback.
//
// The Events channel stays open during a pause and is only closed when the playback ends (Stop or
// the end of the song). Playing again after that opens a new channel: call Events once more.
type Engine struct {
	durationMS int64 // 0 = unknown: it does not stop by itself

	mu         sync.Mutex
	state      model.PlaybackState
	positionMS int64
	eventsChan chan model.PlaybackEvent
	closed     bool // eventsChan has been closed

	// stopChan asks the current run goroutine to end; runDone tells that it has left.
	stopChan chan struct{}
	runDone  chan struct{}

	// The position during the playback is basePos + the real time elapsed since baseTime, which
	// avoids the drift of counting ticks.
	basePos  int64
	baseTime time.Time

	clock Clock
	// Last value read from clock and when it changed, to notice a stuck clock.
	clockPos     int64
	clockMovedAt time.Time
}

// Clock tells the actual position of the song in ms, typically that of the audio being played. ok
// is false when there is no reference available at the moment.
type Clock func() (ms int64, ok bool)

// maxDriftMS is the difference from the Clock beyond which the position is corrected all at once.
const maxDriftMS = 250

// clockStallTimeout is how long the Clock can stand still before being ignored. Audio devices take
// up to about 2s to start, and they are worth waiting for; but one that does not work never
// advances, and then the lyrics have to go on by themselves with the system clock.
const clockStallTimeout = 3 * time.Second

// SetClock makes the engine follow clock instead of only the system clock, so that the lyrics do
// not drift from the audio. Call it before Play.
func (e *Engine) SetClock(clock Clock) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.clock = clock
}

// syncToClockLocked brings the position closer to the one given by the Clock. The audio advances in
// blocks, so following its exact value would make the lyrics move in jerks: small differences are
// corrected little by little, over the system clock, and only the big ones all at once.
func (e *Engine) syncToClockLocked() {
	if e.clock == nil {
		return
	}
	clockPos, ok := e.clock()
	if !ok {
		return
	}
	if clockPos != e.clockPos {
		e.clockPos = clockPos
		e.clockMovedAt = time.Now()
	} else if time.Since(e.clockMovedAt) > clockStallTimeout {
		return
	}
	drift := clockPos - e.currentPositionLocked()
	if drift > maxDriftMS || drift < -maxDriftMS {
		e.basePos += drift
	} else {
		e.basePos += drift / 20
	}
}

// NewEngine creates a new Engine for a song with the given duration
func NewEngine(durationMS int64) *Engine {
	return &Engine{
		durationMS: durationMS,
		state:      model.STOPPED,
		eventsChan: make(chan model.PlaybackEvent, 100),
	}
}

// Events returns the channel to read playback events from
func (e *Engine) Events() <-chan model.PlaybackEvent {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.eventsChan
}

// State returns the current state of the playback engine
func (e *Engine) State() model.PlaybackState {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state
}

// Position returns the current playback position in ms
func (e *Engine) Position() int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.positionMS
}

// Play starts or resumes the playback from the current position
func (e *Engine) Play() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state == model.PLAYING {
		return
	}
	if e.closed {
		e.eventsChan = make(chan model.PlaybackEvent, 100)
		e.closed = false
		e.positionMS = 0
	}
	e.state = model.PLAYING
	e.basePos = e.positionMS
	e.baseTime = time.Now()
	e.clockMovedAt = e.baseTime
	e.stopChan = make(chan struct{})
	e.runDone = make(chan struct{})

	go e.run(e.eventsChan, e.stopChan, e.runDone)
}

// Prepare leaves the song paused at the start, ready for Play, and emits an event with State PAUSED
// so that the screen already shows the beginning. It only has an effect on an engine that has not
// played yet.
func (e *Engine) Prepare() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state != model.STOPPED || e.closed {
		return
	}
	e.state = model.PAUSED
	e.runDone = make(chan struct{})
	close(e.runDone) // there is no running goroutine for Stop to wait for
	e.eventsChan <- model.PlaybackEvent{CurrentTimeMS: e.positionMS, State: model.PAUSED}
}

// Pause pauses the playback keeping the current position, and emits a last event with State PAUSED
func (e *Engine) Pause() {
	e.mu.Lock()
	if e.state != model.PLAYING {
		e.mu.Unlock()
		return
	}
	e.positionMS = max(e.currentPositionLocked(), e.positionMS)
	e.state = model.PAUSED
	close(e.stopChan)
	done := e.runDone
	e.mu.Unlock()
	<-done

	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state != model.PAUSED || e.closed {
		return
	}
	select {
	case e.eventsChan <- model.PlaybackEvent{CurrentTimeMS: e.positionMS, State: model.PAUSED}:
	default: // nobody is reading the events: do not block whoever asked for the pause
	}
}

// Stop ends the playback, resets the position and closes the event channel
func (e *Engine) Stop() {
	e.mu.Lock()
	if e.state == model.STOPPED {
		e.mu.Unlock()
		return
	}
	if e.state == model.PLAYING {
		close(e.stopChan)
	}
	e.state = model.STOPPED
	e.positionMS = 0
	done := e.runDone
	e.mu.Unlock()

	// Only close the channel after run has left: nobody else can be sending on it.
	<-done
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.closed && e.runDone == done {
		close(e.eventsChan)
		e.closed = true
	}
}

// SeekTo changes the current playback position, in milliseconds
func (e *Engine) SeekTo(ms int64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.positionMS = ms
	e.basePos = ms
	e.baseTime = time.Now()
}

func (e *Engine) currentPositionLocked() int64 {
	return e.basePos + time.Since(e.baseTime).Milliseconds()
}

// run executes in a goroutine and emits events as the timeline advances
func (e *Engine) run(events chan<- model.PlaybackEvent, stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()

	totalMS := e.durationMS

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
		}

		e.mu.Lock()
		if e.state != model.PLAYING {
			e.mu.Unlock()
			return
		}
		e.syncToClockLocked()
		pos := max(e.currentPositionLocked(), e.positionMS) // corrections do not make the lyrics go back
		e.positionMS = pos
		e.mu.Unlock()

		select {
		case events <- model.PlaybackEvent{CurrentTimeMS: pos, State: model.PLAYING}:
		case <-stop:
			return
		}

		// If it went past the end of the song, end the playback
		if totalMS > 0 && pos >= totalMS+500 {
			e.mu.Lock()
			if e.state == model.PLAYING {
				e.state = model.STOPPED
				close(e.eventsChan)
				e.closed = true
			}
			e.mu.Unlock()
			return
		}
	}
}
