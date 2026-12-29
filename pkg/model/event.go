package model

// PlaybackState is the current state of the playback
type PlaybackState int

const (
	STOPPED PlaybackState = iota
	PLAYING
	PAUSED
)

// PlaybackEvent is the position and state of the playback, emitted by the engine. What plays or is
// sung at that moment comes from Karaoke, by the position.
type PlaybackEvent struct {
	CurrentTimeMS int64
	State         PlaybackState
}
