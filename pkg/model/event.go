package model

// PlaybackState representa o estado atual da reprodução
type PlaybackState int

const (
	STOPPED PlaybackState = iota
	PLAYING
	PAUSED
)

// PlaybackEvent é a posição e o estado da reprodução, emitidos pelo engine. O que toca ou se canta nesse
// instante sai de Karaoke, pela posição.
type PlaybackEvent struct {
	CurrentTimeMS int64
	State         PlaybackState
}
