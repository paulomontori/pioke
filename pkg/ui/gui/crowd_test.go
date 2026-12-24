package gui

import (
	"testing"

	"pioke/pkg/party"
	"pioke/pkg/song"
)

func requests(n int) []party.Request {
	var q []party.Request
	for i := range n {
		q = append(q, party.Request{ID: i + 1, Song: song.SongMetadata{Title: "A"}, Singer: "Ana"})
	}
	return q
}

func TestQueueStartsByItself(t *testing.T) {
	c := newCrowd(NewFonts(), nil)
	c.open()
	run := func(ticks int, act queueAction) (play bool) {
		for range ticks {
			play, _ = c.step(act)
			act, c.arrived = queueNone, false
			if play {
				return true
			}
		}
		return false
	}
	if run(2*autoplayTicks, queueNone) {
		t.Error("começou sem ninguém na fila")
	}
	c.setQueue(requests(1))
	if !c.arrived || run(autoplayTicks-1, queueNone) || !run(1, queueNone) {
		t.Error("deveria começar no fim da contagem")
	}
	c.open()
	if run(2*autoplayTicks, queueHold) {
		t.Error("começou com a pessoa pedindo para esperar")
	}
	if run(1, queueHold) || !run(autoplayTicks, queueNone) {
		t.Error("deveria voltar a contar")
	}
	if !run(1, queuePlay) {
		t.Error("deveria começar já")
	}
	if _, list := c.step(queueList); !list {
		t.Error("deveria ir para a lista")
	}
}

func TestClickQueue(t *testing.T) {
	c := newCrowd(NewFonts(), nil)
	c.setQueue(requests(12))
	if act := c.clickQueue(sidePadding+20, queueStartY+2*queueRowH+5); act != queueNone || c.selected != 2 {
		t.Errorf("clique na linha: ação %d, selecionada %d", act, c.selected)
	}
	if act := c.clickQueue(queueRight-10, queueStartY+5); act != queueRemove || c.selected != 0 {
		t.Errorf("clique no ×: ação %d, selecionada %d", act, c.selected)
	}
	if act := c.clickQueue(sidePadding+20, queueStartY+queueRows*queueRowH+5); act != queueNone || c.selected != 0 {
		t.Errorf("clique fora da lista: ação %d, selecionada %d", act, c.selected)
	}
	for _, b := range queueButtons {
		if act := c.clickQueue(b.x+5, queueButtonY+5); act != b.action {
			t.Errorf("botão %d: ação %d", b.action, act)
		}
	}
}

func TestQueueFromTheList(t *testing.T) {
	s := NewSelectScreen(testItems(), Settings{Party: true})
	s.SetQuery("a")
	if s.Navigate(navBack) != actionNone || s.query != "" {
		t.Error("o primeiro voltar limpa a busca")
	}
	if s.Navigate(navBack) != actionQueue || s.PointAt(qrX+5, selectListStartY+5, true) != actionQueue {
		t.Error("voltar e o clique no código deveriam abrir a fila")
	}
	s = NewSelectScreen(testItems(), Settings{})
	if s.Navigate(navBack) != actionNone || s.PointAt(qrX+5, selectListStartY+5, true) != actionNone {
		t.Error("com os celulares desligados não há fila")
	}
}

func TestQRCodeFits(t *testing.T) {
	c := newCrowd(NewFonts(), nil)
	for url, least := range map[string]int{"http://192.168.0.111:8080": 6, "http://192.168.100.100:8080": 5} {
		c.setURL(url)
		if n := c.qr.Bounds().Dx(); qrSize/n < least {
			t.Errorf("%s: código de %d pontos em %d pixels, pequeno demais para a câmera", url, n, qrSize)
		}
	}
}
