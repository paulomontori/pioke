package gui

import "testing"

func TestBackToSelectStopsPlaybackOnce(t *testing.T) {
	calls := 0
	a := &App{state: screenPlayback, stopFn: func() { calls++ }}

	a.backToSelect()
	a.backToSelect() // Run chama de novo ao fechar a janela; não pode salvar duas vezes

	if calls != 1 {
		t.Errorf("stopFn chamada %d vezes, esperado 1", calls)
	}
	if a.state != screenSelect {
		t.Errorf("estado = %v, esperado tela de seleção", a.state)
	}
}
