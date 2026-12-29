package audio

import (
	"errors"
	"unsafe"

	"github.com/gen2brain/malgo"

	"pioke/pkg/i18n"
	"pioke/pkg/voice"
)

// Monitor plays the microphone voice while the person sings, with the effects of pkg/voice. It is
// independent of the recording that is scored, which keeps the original voice.
type Monitor struct {
	ctx    *malgo.AllocatedContext
	device *malgo.Device
}

// StartMonitor connects the default microphone to the sound output named output; empty, or an
// output that no longer exists, means the default one. controls may change while it runs.
func StartMonitor(controls *voice.Controls, output string) (*Monitor, error) {
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, i18n.Errorf("error starting the audio: %w", err)
	}
	cfg := malgo.DefaultDeviceConfig(malgo.Duplex)
	cfg.Capture.Format, cfg.Capture.Channels = malgo.FormatF32, 1
	cfg.Playback.Format, cfg.Playback.Channels = malgo.FormatF32, 2
	cfg.Alsa.NoMMap = 1
	var id malgo.DeviceID
	if output != "" {
		devices, _ := ctx.Devices(malgo.Playback)
		for _, d := range devices {
			if d.Name() == output {
				id = d.ID
				cfg.Playback.DeviceID = id.Pointer()
				break
			}
		}
	}

	// The delay is what bothers the singer the most: first try the shortest path in Windows, which
	// requires the device's own sample rate.
	fast := cfg
	fast.PerformanceProfile = malgo.LowLatency
	fast.PeriodSizeInMilliseconds = 5
	fast.Wasapi.NoAutoConvertSRC, fast.Wasapi.NoDefaultQualitySRC = 1, 1
	cfg.PeriodSizeInMilliseconds = 10
	var errs error
	for _, c := range []malgo.DeviceConfig{fast, cfg} {
		var process malgo.DataProc
		device, err := malgo.InitDevice(ctx.Context, c, malgo.DeviceCallbacks{
			Data: func(out, in []byte, frames uint32) { process(out, in, frames) },
		})
		if err != nil {
			errs = errors.Join(errs, err)
			continue
		}
		p := voice.NewProcessor(int(device.SampleRate()), controls)
		process = func(out, in []byte, frames uint32) {
			n := int(frames)
			if n == 0 || len(in) < 4*n || len(out) < 8*n {
				return
			}
			p.Process(unsafe.Slice((*float32)(unsafe.Pointer(&in[0])), n), unsafe.Slice((*float32)(unsafe.Pointer(&out[0])), 2*n))
		}
		if err := device.Start(); err != nil {
			device.Uninit()
			errs = errors.Join(errs, err)
			continue
		}
		return &Monitor{ctx: ctx, device: device}, nil
	}
	_ = ctx.Uninit()
	ctx.Free()
	return nil, i18n.Errorf("error turning on the voice playback: %w", errs)
}

// Stop turns the voice playback off. It may take a moment.
func (m *Monitor) Stop() {
	m.device.Uninit()
	_ = m.ctx.Uninit()
	m.ctx.Free()
}

// Outputs returns the names of the computer's sound outputs.
func Outputs() []string {
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil
	}
	defer ctx.Free()
	defer ctx.Uninit()
	devices, _ := ctx.Devices(malgo.Playback)
	var names []string
	for _, d := range devices {
		names = append(names, d.Name())
	}
	return names
}
