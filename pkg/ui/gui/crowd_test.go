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
		t.Error("it started with nobody in the queue")
	}
	c.setQueue(requests(1))
	if !c.arrived || run(autoplayTicks-1, queueNone) || !run(1, queueNone) {
		t.Error("it should start at the end of the countdown")
	}
	c.open()
	if run(2*autoplayTicks, queueHold) {
		t.Error("it started with the person asking to wait")
	}
	if run(1, queueHold) || !run(autoplayTicks, queueNone) {
		t.Error("it should count again")
	}
	if !run(1, queuePlay) {
		t.Error("it should start now")
	}
	if _, list := c.step(queueList); !list {
		t.Error("it should go to the list")
	}
}

func TestClickQueue(t *testing.T) {
	c := newCrowd(NewFonts(), nil)
	c.setQueue(requests(12))
	if act := c.clickQueue(sidePadding+20, queueStartY+2*queueRowH+5); act != queueNone || c.selected != 2 {
		t.Errorf("click on the row: action %d, selected %d", act, c.selected)
	}
	if act := c.clickQueue(queueRight-10, queueStartY+5); act != queueRemove || c.selected != 0 {
		t.Errorf("click on the ×: action %d, selected %d", act, c.selected)
	}
	if act := c.clickQueue(sidePadding+20, queueStartY+queueRows*queueRowH+5); act != queueNone || c.selected != 0 {
		t.Errorf("click outside the list: action %d, selected %d", act, c.selected)
	}
	for _, b := range queueButtons {
		if act := c.clickQueue(b.x+5, queueButtonY+5); act != b.action {
			t.Errorf("button %d: action %d", b.action, act)
		}
	}
}

func TestQueueFromTheList(t *testing.T) {
	s := NewSelectScreen(testItems(), Settings{Party: true})
	s.SetQuery("a")
	if s.Navigate(navBack) != actionNone || s.query != "" {
		t.Error("the first back clears the search")
	}
	if s.Navigate(navBack) != actionQueue || s.PointAt(qrX+5, selectListStartY+5, true) != actionQueue {
		t.Error("back and a click on the code should open the queue")
	}
	s = NewSelectScreen(testItems(), Settings{})
	if s.Navigate(navBack) != actionNone || s.PointAt(qrX+5, selectListStartY+5, true) != actionNone {
		t.Error("with the phones off there is no queue")
	}
}

func TestQRCodeFits(t *testing.T) {
	c := newCrowd(NewFonts(), nil)
	for url, least := range map[string]int{"http://192.168.0.111:8080": 6, "http://192.168.100.100:8080": 5} {
		c.setURL(url)
		if n := c.qr.Bounds().Dx(); qrSize/n < least {
			t.Errorf("%s: code of %d dots in %d pixels, too small for the camera", url, n, qrSize)
		}
	}
}
