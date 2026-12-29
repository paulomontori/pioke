package gui

import (
	"log"

	"pioke/pkg/audio"
	"pioke/pkg/model"
	"pioke/pkg/voice"
)

// voiceReturn turns the voice playback on and off according to the settings. Opening and closing
// sound devices takes a fraction of a second, so it happens outside the window loop.
type voiceReturn struct {
	controls *voice.Controls
	monitor  *audio.Monitor // nil when off
	on       bool           // how monitor is, or is going to be
	output   string
	busy     chan voiceSwitched // nil when no switch is in progress
	failed   bool

	scaleOf *model.Karaoke // song whose scale is in scale
	scale   [12]bool
}

type voiceSwitched struct {
	monitor *audio.Monitor
	err     error
}

func newVoiceReturn() *voiceReturn { return &voiceReturn{controls: voice.NewControls()} }

// apply leaves the voice playback as in s; called on every frame. After an error, it only tries
// again when the person changes the effect or the output.
func (v *voiceReturn) apply(s, before Settings) {
	v.controls.SetEffect(s.Effect)
	v.controls.SetVolume(float64(s.VoiceVolume) / 100)
	if v.busy != nil {
		select {
		case done := <-v.busy:
			v.busy, v.monitor, v.failed = nil, done.monitor, done.err != nil
			if done.err != nil {
				log.Print(done.err)
			}
		default:
			return
		}
	}
	if s.Effect != before.Effect {
		v.failed = false
	}
	on := s.Effect != voice.Off
	if on == v.on && (!on || s.VoiceOutput == v.output) && !(on && v.monitor == nil && !v.failed) {
		return
	}
	old := v.monitor
	v.on, v.output, v.monitor, v.failed = on, s.VoiceOutput, nil, false
	v.busy = make(chan voiceSwitched, 1)
	go func(ch chan<- voiceSwitched, output string) {
		if old != nil {
			old.Stop()
		}
		var done voiceSwitched
		if on {
			done.monitor, done.err = audio.StartMonitor(v.controls, output)
		}
		ch <- done
	}(v.busy, s.VoiceOutput)
}

// close turns the voice playback off and waits.
func (v *voiceReturn) close() {
	if v.busy != nil {
		v.monitor = (<-v.busy).monitor
		v.busy = nil
	}
	if v.monitor != nil {
		v.monitor.Stop()
		v.monitor = nil
	}
}

const (
	// The voice may come a little late or early in relation to the note.
	targetBeforeMS = 80
	targetAfterMS  = 250
)

// follow points the tuning at the notes of song around posMS; a nil song means no song.
func (v *voiceReturn) follow(song *model.Karaoke, posMS int64) {
	if song == nil {
		v.controls.SetTarget(voice.Target{})
		return
	}
	if song != v.scaleOf {
		v.scaleOf, v.scale = song, scaleOf(song)
	}
	t := voice.Target{Scale: v.scale}
	for _, n := range song.Melody {
		if n.StartMS <= posMS+targetBeforeMS && n.StartMS+n.DurationMS >= posMS-targetAfterMS {
			t.Notes = append(t.Notes, n.Key)
		}
	}
	v.controls.SetTarget(t)
}

// scaleOf returns the notes the melody uses or, without a melody, the ones the accompaniment uses.
func scaleOf(song *model.Karaoke) (scale [12]bool) {
	add := func(notes []model.Note) {
		for _, n := range notes {
			scale[((n.Key%12)+12)%12] = true
		}
	}
	add(song.Melody)
	if len(song.Melody) == 0 {
		for _, t := range song.Tracks {
			if !t.Drums {
				add(t.Notes)
			}
		}
	}
	return scale
}
