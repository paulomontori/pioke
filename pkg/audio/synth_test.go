package audio

import (
	"bytes"
	"testing"
	"time"

	"pioke/pkg/synth"
)

// O Oto só aceita um contexto por processo; a segunda música precisa continuar com áudio.
func TestNewSynthWorksMoreThanOnce(t *testing.T) {
	first := NewSynth()
	if !first.enabled {
		t.Skip("sem dispositivo de áudio neste ambiente")
	}
	first.Play(bytes.NewReader(make([]byte, 4096)))
	first.Stop()

	second := NewSynth()
	if !second.enabled {
		t.Fatal("a segunda chamada a NewSynth ficou sem áudio")
	}
	if first.ctx != second.ctx {
		t.Error("esperava o mesmo contexto Oto nas duas chamadas")
	}
}

func TestPositionFollowsPlayback(t *testing.T) {
	s := NewSynth()
	if !s.enabled {
		t.Skip("sem dispositivo de áudio neste ambiente")
	}
	if _, ok := s.PositionMS(); ok {
		t.Error("não deveria haver posição antes de Play")
	}
	s.Play(bytes.NewReader(make([]byte, 10*synth.SampleRate*synth.ChannelCount*synth.BytesPerSample)))

	// O dispositivo pode levar alguns segundos para começar a consumir áudio na primeira vez.
	deadline := time.Now().Add(6 * time.Second)
	for ms, _ := s.PositionMS(); ms < 300; ms, _ = s.PositionMS() {
		if time.Now().After(deadline) {
			t.Skip("o dispositivo de áudio não começou a tocar")
		}
		time.Sleep(10 * time.Millisecond)
	}

	a, okA := s.PositionMS()
	time.Sleep(time.Second)
	b, okB := s.PositionMS()
	s.Stop()
	if !okA || !okB || b-a < 700 || b-a > 1300 {
		t.Errorf("em 1s a posição foi de %dms para %dms (ok=%v,%v)", a, b, okA, okB)
	}
	if _, ok := s.PositionMS(); ok {
		t.Error("não deveria haver posição depois de Stop")
	}
}
