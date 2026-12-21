package audio

import "testing"

// O Oto só aceita um contexto por processo; a segunda música precisa continuar com áudio.
func TestNewSynthWorksMoreThanOnce(t *testing.T) {
	first := NewSynth()
	if !first.enabled {
		t.Skip("sem dispositivo de áudio neste ambiente")
	}
	first.Play(make([]byte, 4096))
	first.Stop()

	second := NewSynth()
	if !second.enabled {
		t.Fatal("a segunda chamada a NewSynth ficou sem áudio")
	}
	if first.ctx != second.ctx {
		t.Error("esperava o mesmo contexto Oto nas duas chamadas")
	}
}
