package synth

import (
	"io"
	"log"
	"sync"
	"time"

	"pioke/pkg/i18n"
	"pioke/pkg/model"
)

const bytesPerFrame = ChannelCount * BytesPerSample

// Stream is the sound of a song, as 16-bit stereo PCM, which can be played while the rest is still
// being generated. The result does not depend on when it is read: playing and exporting give
// exactly the same sound.
type Stream struct {
	mu        sync.Mutex
	changed   *sync.Cond
	pcm       []byte // already of the final size; only pcm[:ready] is valid
	ready     int
	done      bool
	cancelled bool
	started   time.Time // when the first part was ready to be generated
}

func newStream() *Stream {
	st := &Stream{}
	st.changed = sync.NewCond(&st.mu)
	return st
}

// NewStream wraps a sound that is already complete.
func NewStream(pcm []byte) *Stream {
	st := newStream()
	st.pcm, st.ready, st.done = pcm, len(pcm), true
	return st
}

// StreamSong starts generating the song's sound in the background. guideGain is the volume of the
// guide melody, from 0 (only the accompaniment, see RenderBackingWithTimbre) to 1.
func StreamSong(s *model.Karaoke, timbre Timbre, guideGain float64) *Stream {
	st := newStream()
	go func() {
		if timbre == TimbreReal {
			err := st.renderReal(s, guideGain)
			if err == nil {
				return
			}
			log.Printf(i18n.T("timbre %s unavailable, using %s: %v"), TimbreReal, TimbreAdditive, err)
		}
		// The light timbres are generated line by line, not from start to finish: they are ready
		// all at once.
		pcm := renderLight(s, timbre, guideGain)
		st.begin(len(pcm))
		copy(st.pcm, pcm)
		st.advance(len(pcm))
		st.finish()
	}()
	return st
}

func (st *Stream) begin(size int) {
	pcm := make([]byte, size)
	st.mu.Lock()
	defer st.mu.Unlock()
	st.pcm, st.started = pcm, time.Now()
	st.changed.Broadcast()
}

// advance reports that n more bytes are ready, and returns false if nobody wants the sound anymore.
func (st *Stream) advance(n int) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.ready += n
	st.changed.Broadcast()
	return !st.cancelled
}

func (st *Stream) finish() {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.done = true
	st.changed.Broadcast()
}

// Cancel interrupts the generation. What was already done stays valid.
func (st *Stream) Cancel() {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.cancelled = true
	st.changed.Broadcast()
}

// Bytes waits for the whole song to be ready and returns the sound.
func (st *Stream) Bytes() []byte {
	st.mu.Lock()
	defer st.mu.Unlock()
	for !st.done && !st.cancelled {
		st.changed.Wait()
	}
	return st.pcm[:st.ready]
}

// Rendered returns what is already done, without waiting.
func (st *Stream) Rendered() []byte {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.pcm[:st.ready]
}

const (
	// minLead is how much sound has to be ready before playback starts, to cover the machine's ups
	// and downs.
	minLead = 4 * time.Second
	// minMeasure is the minimum generated to measure the machine's speed.
	minMeasure = 2 * time.Second
	// paceMargin is the slack required: generating the rest has to take much less than playing it,
	// because during the song the machine also draws the screen and listens to the microphone.
	paceMargin = 1.6
)

// WaitPlayable waits until the song can be played from start to finish without running out of
// sound: a small part, on a machine that generates the sound faster than it plays, or more, on a
// slow one. It returns false if it was cancelled.
func (st *Stream) WaitPlayable() bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	for !st.done && !st.cancelled && !st.playableLocked() {
		st.changed.Wait()
	}
	return !st.cancelled
}

func (st *Stream) playableLocked() bool {
	if st.started.IsZero() {
		return false
	}
	return playable(duration(st.ready), duration(len(st.pcm)), time.Since(st.started))
}

// playable decides whether ready is already enough to start a song that lasts total, having taken
// spent to generate it.
func playable(ready, total, spent time.Duration) bool {
	if ready < min(minMeasure, total) {
		return false
	}
	left := total - ready
	needed := time.Duration(float64(left) * float64(spent) / float64(ready) * paceMargin)
	// While it plays, the rest is generated: only what exceeds the song's duration has to be ready
	// beforehand.
	return ready >= minLead && needed <= total || left == 0
}

func duration(bytes int) time.Duration {
	return time.Duration(bytes/bytesPerFrame) * time.Second / SampleRate
}

// NewReader reads the sound from the start. If the reading catches up with what is ready, Read
// returns 0 bytes instead of waiting: the player goes silent and continues from the same point when
// there is more.
func (st *Stream) NewReader() io.Reader { return &streamReader{st: st} }

type streamReader struct {
	st  *Stream
	pos int
}

func (r *streamReader) Read(p []byte) (int, error) {
	r.st.mu.Lock()
	n := copy(p, r.st.pcm[r.pos:r.st.ready])
	r.pos += n
	ended := (r.st.done || r.st.cancelled) && r.pos == r.st.ready
	r.st.mu.Unlock()
	switch {
	case n > 0:
		return n, nil
	case ended:
		return 0, io.EOF
	}
	time.Sleep(2 * time.Millisecond) // readers tend to try again right away
	return 0, nil
}
