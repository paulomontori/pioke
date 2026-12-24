package audio

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/gen2brain/malgo"

	"pioke/pkg/voice"
)

// Monitor toca a voz do microfone enquanto a pessoa canta, com os efeitos de pkg/voice. É independente da
// gravação que vale nota, que continua com a voz original.
type Monitor struct {
	ctx    *malgo.AllocatedContext
	device *malgo.Device
}

// StartMonitor liga o microfone padrão à saída de som com o nome output; vazio, ou uma saída que não existe
// mais, é a padrão. controls pode mudar enquanto ele funciona.
func StartMonitor(controls *voice.Controls, output string) (*Monitor, error) {
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, fmt.Errorf("erro ao iniciar o áudio: %w", err)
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

	// O atraso é o que mais incomoda quem canta: primeiro tenta o caminho mais curto do Windows, que exige a
	// frequência do próprio aparelho.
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
	return nil, fmt.Errorf("erro ao ligar o retorno da voz: %w", errs)
}

// Stop desliga o retorno. Pode levar um instante.
func (m *Monitor) Stop() {
	m.device.Uninit()
	_ = m.ctx.Uninit()
	m.ctx.Free()
}

// Outputs retorna os nomes das saídas de som do computador.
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
