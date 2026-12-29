package audio

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"pioke/pkg/i18n"
	"pioke/pkg/synth"

	"github.com/ebitengine/oto/v3"
)

// Synth is the audio output: a player on the process's Oto context, which plays the PCM of a
// synth.Stream instead of synthesizing note by note in real time. The live playback sounds exactly
// like the exported file, and the audio driver itself does the timing.
type Synth struct {
	ctx     *oto.Context
	player  *oto.Player
	source  *countingReader
	click   *oto.Player // countdown click (see Click)
	volume  float64
	enabled bool

	mu sync.Mutex // protects click and volume
}

// countingReader counts how many bytes of the PCM the player has read.
type countingReader struct {
	r    io.Reader
	read atomic.Int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.read.Add(int64(n))
	return n, err
}

var audioDebug = os.Getenv("PIOKE_AUDIO_DEBUG") != ""

// otoContext creates, on the first call, the process's only Oto context and reuses it from then on.
// Oto allows only one context per process: creating one per song left every playback after the
// first (e.g. the second song picked in the GUI) silent.
var otoContext = sync.OnceValues(func() (*oto.Context, error) {
	ctx, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:   synth.SampleRate,
		ChannelCount: synth.ChannelCount,
		Format:       oto.FormatSignedInt16LE,
	})
	if err != nil {
		return nil, err
	}
	<-ready
	return ctx, nil
})

// NewSynth prepares an audio output on the process's shared Oto context. It can be called once per
// song. Call Play to start playing a PCM buffer.
func NewSynth() *Synth {
	ctx, err := otoContext()
	if err != nil {
		fmt.Printf(i18n.T("[AUDIO ENGINE] Warning: audio device unavailable: %v\n"), err)
		return &Synth{enabled: false}
	}
	return &Synth{ctx: ctx, enabled: true, volume: 1}
}

// Play starts playing the 16-bit stereo PCM read from pcm, typically a synth.Stream. If pcm.Read
// returns 0 bytes without an error, because there is no more sound yet, the player goes silent and
// the position does not advance.
func (s *Synth) Play(pcm io.Reader) {
	s.Prepare(pcm)
	s.Resume()
}

// Prepare leaves the sound ready to play; Resume starts it.
func (s *Synth) Prepare(pcm io.Reader) {
	if !s.enabled {
		return
	}

	s.source = &countingReader{r: pcm}
	player := s.ctx.NewPlayer(s.source)
	player.SetVolume(s.volume)
	s.player = player

	if audioDebug {
		go func() {
			for i := 0; i < 30; i++ {
				time.Sleep(time.Second)
				fmt.Printf("[AUDIO DEBUG t=%ds] IsPlaying=%v BufferedSize=%d Err=%v Volume=%v\n",
					i+1, player.IsPlaying(), player.BufferedSize(), player.Err(), player.Volume())
			}
		}()
	}
}

// PositionMS returns how many milliseconds of the PCM have gone out to the audio driver. ok is
// false when no audio is playing (no device, a device with an error, or the PCM is over), and then
// the position is no use as a time reference.
func (s *Synth) PositionMS() (ms int64, ok bool) {
	if s.player == nil || s.ctx.Err() != nil || !s.player.IsPlaying() {
		return 0, false
	}
	// What the player has read but still holds in the buffer has not been played.
	played := max(s.source.read.Load()-int64(s.player.BufferedSize()), 0)
	const bytesPerSecond = synth.SampleRate * synth.ChannelCount * synth.BytesPerSample
	return played * 1000 / bytesPerSecond, true
}

// Pause suspends the current playback, if any; Resume continues from the same point.
func (s *Synth) Pause() {
	if s.player != nil {
		s.player.Pause()
	}
}

// Resume continues a playback suspended by Pause or starts the one prepared by Prepare.
func (s *Synth) Resume() {
	if s.player != nil {
		s.player.Play()
	}
}

// SetVolume changes the volume of the current playback, from 0 to 1.
func (s *Synth) SetVolume(v float64) {
	s.mu.Lock()
	s.volume = v
	s.mu.Unlock()
	if s.player != nil {
		s.player.SetVolume(v)
	}
}

// Click plays a short sound outside the song, which may be paused, at the song's volume.
func (s *Synth) Click(pcm []byte) {
	if !s.enabled || len(pcm) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.click = s.ctx.NewPlayer(bytes.NewReader(pcm)) // kept so that it is not discarded before it sounds
	s.click.SetVolume(s.volume)
	s.click.Play()
}

// Stop ends the current playback, if any.
func (s *Synth) Stop() {
	if s.player != nil {
		s.player.Pause()
	}
}
