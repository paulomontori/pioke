package audio

import (
	"bytes"
	"sync"

	"github.com/gen2brain/malgo"

	"pioke/pkg/i18n"
)

// MicRecorder captures audio from the default microphone as 16-bit mono PCM, accumulating it in
// memory from the moment NewMicRecorder returns until Stop is called.
type MicRecorder struct {
	sampleRate int

	ctx    *malgo.AllocatedContext
	device *malgo.Device

	mu     sync.Mutex
	buf    bytes.Buffer
	paused bool
}

// NewMicRecorder initializes the system's default capture device and starts recording right away.
func NewMicRecorder(sampleRate int) (*MicRecorder, error) {
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, func(string) {})
	if err != nil {
		return nil, i18n.Errorf("error initializing the audio context: %w", err)
	}

	r := &MicRecorder{ctx: ctx, sampleRate: sampleRate}

	deviceConfig := malgo.DefaultDeviceConfig(malgo.Capture)
	deviceConfig.Capture.Format = malgo.FormatS16
	deviceConfig.Capture.Channels = 1
	deviceConfig.SampleRate = uint32(sampleRate)

	callbacks := malgo.DeviceCallbacks{
		Data: func(_, captured []byte, _ uint32) {
			r.mu.Lock()
			if !r.paused {
				r.buf.Write(captured)
			}
			r.mu.Unlock()
		},
	}

	device, err := malgo.InitDevice(ctx.Context, deviceConfig, callbacks)
	if err != nil {
		_ = ctx.Uninit()
		ctx.Free()
		return nil, i18n.Errorf("error initializing the capture device (microphone): %w", err)
	}

	if err := device.Start(); err != nil {
		device.Uninit()
		_ = ctx.Uninit()
		ctx.Free()
		return nil, i18n.Errorf("error starting the microphone capture: %w", err)
	}

	r.device = device
	return r, nil
}

// SetPaused suspends or resumes the recording. What the microphone picks up during the pause is
// discarded, so that the recording stays aligned with the song.
func (r *MicRecorder) SetPaused(paused bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.paused = paused
}

// PositionMS returns how many milliseconds have been recorded.
func (r *MicRecorder) PositionMS() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	const bytesPerSample = 2
	return int64(r.buf.Len()/bytesPerSample) * 1000 / int64(r.sampleRate)
}

// Latest returns a copy of the last n samples recorded, or fewer if there are not that many yet.
func (r *MicRecorder) Latest(n int) []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	const bytesPerSample = 2
	data := r.buf.Bytes()
	data = data[:len(data)/bytesPerSample*bytesPerSample]
	return bytes.Clone(data[max(len(data)-n*bytesPerSample, 0):])
}

// Stop ends the capture and releases the device, returning the 16-bit mono PCM recorded so far.
func (r *MicRecorder) Stop() []byte {
	if r.device != nil {
		r.device.Uninit()
	}
	if r.ctx != nil {
		_ = r.ctx.Uninit()
		r.ctx.Free()
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	return r.buf.Bytes()
}
