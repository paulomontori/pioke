package audio

import (
	"os"
	"testing"
	"time"

	"pioke/pkg/voice"
)

// It needs a microphone and a sound output, so it only runs on request
// (PIOKE_TEST_MONITOR=seconds).
func TestMonitor(t *testing.T) {
	d, err := time.ParseDuration(os.Getenv("PIOKE_TEST_MONITOR"))
	if err != nil {
		t.Skip("set PIOKE_TEST_MONITOR, e.g. 3s")
	}
	controls := voice.NewControls()
	controls.SetEffect(voice.Autotune)
	controls.SetTarget(voice.Target{Notes: []int{60}})
	t.Logf("outputs: %q", Outputs())
	m, err := StartMonitor(controls, os.Getenv("PIOKE_TEST_OUTPUT"))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("sample rate: %d", m.device.SampleRate())
	time.Sleep(d)
	m.Stop()
}
