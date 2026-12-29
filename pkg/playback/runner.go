// Package playback runs the live playback of a song (TUI + audio) and its export to an MP3 or WAV
// file. It is the shared logic used by every PioKe CLI entry point, so that there are no two
// diverging copies of the same behavior.
package playback

import (
	"sync"
	"time"

	"pioke/pkg/audio"
	"pioke/pkg/engine"
	"pioke/pkg/i18n"
	"pioke/pkg/model"
	"pioke/pkg/scoring"
	"pioke/pkg/synth"
	"pioke/pkg/ui"
	"pioke/pkg/ui/tui"
)

// Options gathers the choices of whoever plays a song.
type Options struct {
	// Timbre is the synthesis engine used (see synth.Timbre).
	Timbre synth.Timbre
	// Record captures the microphone during the playback and saves it in recordings/ (see
	// RecordingMeta), to score the singing afterwards.
	Record bool
	// NoGuide plays only the accompaniment, without the guide melody (see
	// synth.RenderBackingWithTimbre).
	NoGuide bool
	// GuideVolume is the volume of the guide melody relative to normal, from 1 to 100; 0 = 100.
	GuideVolume int
	// Transpose changes the key, in semitones, and Speed the speed, as a percentage of the original
	// (0 = 100); see Arrange.
	Transpose int
	Speed     int
	// LeadIn makes a song whose lyrics start right at the beginning wait for a countdown, with the
	// lyrics on screen.
	LeadIn bool
	// SongFile is the original path of the song, kept in the recording's metadata.
	SongFile string
}

// Render synthesizes the song's full audio. It may take a few seconds on modest devices (e.g.
// Raspberry Pi): do not call it in the loop of a graphical interface. To play it, use Stream.
func Render(s *model.Karaoke, opts Options) []byte { return Stream(s, opts).Bytes() }

// Stream starts generating the song's audio in the background. Wait for WaitPlayable before Start.
func Stream(s *model.Karaoke, opts Options) *synth.Stream {
	synth.CountClick() // get the countdown click ready now, so that the first one is not late
	if opts.NoGuide {
		return synth.StreamSong(s, opts.Timbre, 0)
	}
	gain := 1.0
	if opts.GuideVolume > 0 {
		gain = float64(opts.GuideVolume) / 100
	}
	return synth.StreamSong(s, opts.Timbre, gain)
}

// Session is a song being played, started by Start.
type Session struct {
	song    *model.Karaoke
	sound   *synth.Stream
	opts    Options
	eng     *engine.Engine
	synth   *audio.Synth
	mic     *audio.MicRecorder // nil when not recording
	done    chan struct{}
	stopped sync.Once
	discard bool // see Discard

	// Filled in by Stop.
	stoppedAtMS int64 // where the song was interrupted, or 0 if it played to the end
	recording   *Recording

	recordStart, playbackStart time.Time

	// lateStart notices whether the sound took a while to start. Only forwardEvents touches it, and
	// it is only read after done closes.
	lateStart lateStart

	countdownStep time.Duration // copy of countdownStep made in Start

	pauseMu   sync.Mutex
	countdown chan struct{} // closed to cancel the countdown in progress; nil outside it

	voice scoring.VoiceMeter // see VoicePitch

	countdownTicks chan int // takes the countdown to the goroutine that feeds the renderer
}

// resumeCountdown is the countdown shown before the song resumes from a pause or starts (see
// Options.LeadIn), one number every countdownStep, for the singer to get ready.
const resumeCountdown = 3

var countdownStep = time.Second // a variable only so that the tests do not have to wait

// Song returns the song being played.
func (s *Session) Song() *model.Karaoke { return s.song }

// SetVolume changes the volume of everything that plays, from 0 to 100, even in the middle of the
// song.
func (s *Session) SetVolume(percent int) { s.synth.SetVolume(float64(percent) / 100) }

// HasMic tells whether the microphone is recording.
func (s *Session) HasMic() bool { return s.mic != nil }

// VoicePitch returns the frequency being sung right now; ok is false if there is no voice or
// microphone. It must be called from a single goroutine.
func (s *Session) VoicePitch() (freqHz float64, ok bool) {
	if s.mic == nil {
		return 0, false
	}
	pcm := s.mic.Latest(s.voice.WindowSamples(synth.SampleRate))
	return s.voice.Hear(scoring.DecodePCM16Mono(pcm), synth.SampleRate)
}

// Done returns a channel that is closed when the playback ends, because the song reached its end or
// because of Stop.
func (s *Session) Done() <-chan struct{} { return s.done }

// TogglePause pauses the song or, if it is already paused, resumes it from the same point after a
// countdown. Sound, lyrics and microphone recording stop and resume together. Called during the
// countdown, it cancels the resume and keeps the pause. It does nothing if the song has already
// ended.
func (s *Session) TogglePause() {
	s.pauseMu.Lock()
	defer s.pauseMu.Unlock()
	if s.countdown != nil {
		s.cancelCountdownLocked()
		s.showCountdownLocked(0)
		return
	}
	switch s.eng.State() {
	case model.PLAYING:
		s.synth.Pause()
		if s.mic != nil {
			s.mic.SetPaused(true)
		}
		s.eng.Pause()
	case model.PAUSED:
		s.countdown = make(chan struct{})
		go s.resumeAfterCountdown(s.countdown)
	}
}

func (s *Session) resumeAfterCountdown(cancel chan struct{}) {
	click := synth.CountClick()
	for n := resumeCountdown; n > 0; n-- {
		s.pauseMu.Lock()
		if s.countdown != cancel {
			s.pauseMu.Unlock()
			return
		}
		s.showCountdownLocked(n)
		s.synth.Click(click)
		s.pauseMu.Unlock()

		select {
		case <-cancel:
			return
		case <-time.After(s.countdownStep):
		}
	}

	s.pauseMu.Lock()
	defer s.pauseMu.Unlock()
	if s.countdown != cancel {
		return
	}
	s.countdown = nil
	if s.mic != nil {
		s.mic.SetPaused(false)
	}
	s.synth.Resume()
	s.eng.Play()
}

func (s *Session) cancelCountdownLocked() {
	if s.countdown != nil {
		close(s.countdown)
		s.countdown = nil
	}
}

func (s *Session) showCountdownLocked(n int) {
	select {
	case s.countdownTicks <- n:
	case <-s.done:
	}
}

// recordingOffsetMS returns the point of the recording that corresponds to the start of the song.
func (s *Session) recordingOffsetMS() int64 {
	if s.lateStart.found {
		return s.lateStart.offsetMS
	}
	return s.playbackStart.Sub(s.recordStart).Milliseconds()
}

// forwardEvents passes the engine's events and the resume countdown on to the renderer, until the
// engine ends. Everything goes through here so that the renderer never gets the two out of order.
func (s *Session) forwardEvents(events <-chan model.PlaybackEvent, renderer ui.Renderer) {
	defer close(s.done)
	last := ui.PlaybackEvent{Song: s.song}
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				return
			}
			last.Position = ev.CurrentTimeMS
			last.Paused = ev.State == model.PAUSED
			if last.Paused {
				s.lateStart.pause()
			} else {
				last.Countdown = 0
				if s.mic != nil {
					if pos, ok := s.synth.PositionMS(); ok {
						s.lateStart.observe(time.Now(), pos, s.mic.PositionMS())
					}
				}
			}
		case n := <-s.countdownTicks:
			last.Paused = true
			last.Countdown = n
		}
		_ = renderer.RenderTick(last)
	}
}

// Stop ends the engine, the audio and the recording, and must be called even if the song already
// ended by itself, to make sure that the recording (if any) is saved. After it returns, the
// renderer gets no more events from this song. Repeated calls have no effect.
func (s *Session) Stop() {
	s.stopped.Do(func() {
		s.pauseMu.Lock()
		defer s.pauseMu.Unlock()
		s.cancelCountdownLocked()
		if s.eng.State() != model.STOPPED { // the engine stops by itself at the end of the song
			s.stoppedAtMS = max(s.eng.Position(), 1)
		}
		s.eng.Stop()
		s.synth.Stop()
		<-s.done
		if s.discard || stoppedBeforeSinging(s.song, s.stoppedAtMS) {
			s.sound.Cancel()
			if s.mic != nil {
				s.mic.Stop() // there is no singing worth keeping
			}
			return
		}
		if s.stoppedAtMS > 0 {
			s.sound.Cancel() // what played is already done
		}
		s.recording = finishRecording(s.mic, s.recordStart, s.recordingOffsetMS(), s.stoppedAtMS, s.song, s.sound.Rendered(), s.opts)
	})
}

// Discard is Stop without keeping the recording, for a song that is going to restart.
func (s *Session) Discard() {
	s.discard = true
	s.Stop()
}

// Recording returns the singing to score, or nil if there was no recording or there is nothing to
// score (see HasSinging; the file of a song without lyrics is saved anyway). For an interrupted
// song, what was sung up to that point counts. Only valid after Stop.
func (s *Session) Recording() *Recording {
	if !s.HasSinging() {
		return nil
	}
	return s.recording
}

// Scorable tells whether the song can be scored: only those with lyrics to sing and a melody to
// compare with.
func Scorable(s *model.Karaoke) bool {
	_, ok := s.FirstLyricMS()
	return ok && len(s.Melody) > 0
}

// HasSinging tells whether the song can be scored (see Scorable) and got past some note of the
// melody before being interrupted. Only valid after Stop.
func (s *Session) HasSinging() bool {
	return Scorable(s.song) && !stoppedBeforeSinging(s.song, s.stoppedAtMS)
}

// Start starts playing sound (see Stream) + the synchronization engine (and, optionally, the
// microphone capture) without blocking: the engine's events are forwarded to renderer.RenderTick in
// a goroutine of its own, so concurrent calls to the renderer (e.g. a GUI screen redrawing at
// ~60fps) see the latest state without having to run a state machine of their own.
//
// The sound is generated ahead of time, not note by note in real time: this way it sounds exactly
// like the exported file, without depending on a real-time scheduler (subject to GC delays,
// goroutine switches and OS jitter) to hit every note change.
func Start(s *model.Karaoke, renderer ui.Renderer, sound *synth.Stream, opts Options) *Session {
	// The microphone capture starts before the playback: the actual offset between the two moments
	// (which can vary with the initialization of the capture device) is measured and saved, instead
	// of assuming that both start exactly together.
	micRecorder, recordStart := startRecording(opts.Record)

	audioSynth := audio.NewSynth()
	eng := engine.NewEngine(s.DurationMS)
	eng.SetClock(audioSynth.PositionMS) // the lyrics follow the audio, not a separate clock

	// With the initial countdown, the song is born paused: microphone, sound and lyrics start
	// together at the end of it.
	leadIn := opts.LeadIn && needsLeadIn(s)
	var playbackStart time.Time
	if leadIn {
		playbackStart = recordStart
		if micRecorder != nil {
			micRecorder.SetPaused(true)
			playbackStart = recordStart.Add(time.Duration(micRecorder.PositionMS()) * time.Millisecond)
		}
		audioSynth.Prepare(sound.NewReader())
		eng.Prepare()
	} else {
		playbackStart = time.Now()
		audioSynth.Play(sound.NewReader())
		eng.Play()
	}

	session := &Session{
		song: s, sound: sound, opts: opts, eng: eng, synth: audioSynth, mic: micRecorder,
		done: make(chan struct{}), countdownTicks: make(chan int), countdownStep: countdownStep, recordStart: recordStart, playbackStart: playbackStart,
	}
	go session.forwardEvents(eng.Events(), renderer)
	if leadIn {
		session.TogglePause() // starts the countdown
	}
	return session
}

// Run starts the TUI and the playback (see Start) of the given song. It blocks until the TUI ends.
// It returns the recorded singing, if any (see Session.Recording).
func Run(s *model.Karaoke, termUI *tui.TerminalUI, opts Options) (*Recording, error) {
	opts.LeadIn = true
	var session *Session // set before termUI.Run, which is when keys start to arrive
	termUI.OnTogglePause(func() { session.TogglePause() })
	termUI.DisplayHeader(s)
	if err := termUI.Init(); err != nil {
		return nil, i18n.Errorf("error starting the TUI: %w", err)
	}

	sound := Stream(s, opts)
	sound.WaitPlayable()
	session = Start(s, termUI, sound, opts)

	go func() {
		<-session.Done()
		termUI.Close()
	}()

	runErr := termUI.Run()

	session.Stop()

	if runErr != nil {
		return nil, i18n.Errorf("error in the terminal interface: %w", runErr)
	}
	return session.Recording(), nil
}
