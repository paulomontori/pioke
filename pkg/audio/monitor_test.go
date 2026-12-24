package audio

import (
	"os"
	"testing"
	"time"

	"pioke/pkg/voice"
)

// Precisa de um microfone e uma saída de som, então só roda quando pedido (PIOKE_TEST_MONITOR=segundos).
func TestMonitor(t *testing.T) {
	d, err := time.ParseDuration(os.Getenv("PIOKE_TEST_MONITOR"))
	if err != nil {
		t.Skip("defina PIOKE_TEST_MONITOR, ex: 3s")
	}
	controls := voice.NewControls()
	controls.SetEffect(voice.Autotune)
	controls.SetTarget(voice.Target{Notes: []int{60}})
	t.Logf("saídas: %q", Outputs())
	m, err := StartMonitor(controls, os.Getenv("PIOKE_TEST_OUTPUT"))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("frequência: %d", m.device.SampleRate())
	time.Sleep(d)
	m.Stop()
}
