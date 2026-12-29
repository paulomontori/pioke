package playback

import "time"

const (
	// lateStartStall is how long the audio position has to stand still, at the start of the song,
	// to count as a device that has not started playing yet. It is well above the size of the
	// blocks in which the audio normally advances.
	lateStartStall = 150 * time.Millisecond
	// lateStartWindowMS limits the search to the start of the song: after that, a stall is a
	// momentary audio glitch, not the start.
	lateStartWindowMS = 500
)

// lateStart finds out at which point of the recording the song began to sound when the audio device
// takes a while to come on (up to about 2s on some systems). In that case the driver swallows the
// first block and stands still until the device starts: the moment the position moves again is the
// start of the sound. Using the moment playback was requested would shift the whole recording.
type lateStart struct {
	started   bool
	audioPos  int64
	changedAt time.Time

	found    bool
	offsetMS int64
}

// pause says that the song was paused, so that the time standing still does not count as a device
// delay.
func (l *lateStart) pause() { l.started = false }

// observe registers the position of the audio and of the recording, both in ms, at the moment now.
func (l *lateStart) observe(now time.Time, audioPos, recordedMS int64) {
	if !l.started {
		l.started = true
		l.audioPos, l.changedAt = audioPos, now
		return
	}
	if audioPos == l.audioPos {
		return
	}
	if l.audioPos < lateStartWindowMS && now.Sub(l.changedAt) >= lateStartStall {
		l.found = true
		l.offsetMS = recordedMS
	}
	l.audioPos, l.changedAt = audioPos, now
}
