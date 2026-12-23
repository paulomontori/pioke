package engine

import (
	"testing"
	"time"

	"pioke/pkg/songfile"
)

func TestEnginePlayback(t *testing.T) {
	song := &songfile.Song{
		Title:  "Test Engine Song",
		Artist: "Test Engine Artist",
		Timeline: []songfile.TimelineEvent{
			{
				TimeMS: 20,
				Lyric:  "First Event",
			},
			{
				TimeMS: 50,
				Lyric:  "Second Event",
			},
		},
	}

	eng := NewEngine(song)

	if eng.State() != STOPPED {
		t.Errorf("Estado inicial esperado STOPPED, obtido %v", eng.State())
	}

	eng.Play()
	if eng.State() != PLAYING {
		t.Errorf("Estado após Play esperado PLAYING, obtido %v", eng.State())
	}

	var eventsReceived int
	var receivedFirst, receivedSecond bool
	timeout := time.After(300 * time.Millisecond)

Loop:
	for {
		select {
		case ev := <-eng.Events():
			eventsReceived++
			if ev.ActiveEvent != nil {
				if ev.ActiveEvent.Lyric == "First Event" {
					receivedFirst = true
				}
				if ev.ActiveEvent.Lyric == "Second Event" {
					receivedSecond = true
				}
			}
			if receivedFirst && receivedSecond {
				break Loop
			}
		case <-timeout:
			t.Fatalf("Timeout aguardando eventos do engine. Recebidos: %d, First: %v, Second: %v", eventsReceived, receivedFirst, receivedSecond)
		}
	}

	eng.Pause()
	if eng.State() != PAUSED {
		t.Errorf("Estado após Pause esperado PAUSED, obtido %v", eng.State())
	}

	eng.Stop()
	if eng.State() != STOPPED {
		t.Errorf("Estado após Stop esperado STOPPED, obtido %v", eng.State())
	}
	if eng.Position() != 0 {
		t.Errorf("Posição após Stop esperada 0, obtida %v", eng.Position())
	}
}

func TestEngineSeek(t *testing.T) {
	song := &songfile.Song{Title: "Seek Test"}
	eng := NewEngine(song)

	eng.SeekTo(1500)
	if eng.Position() != 1500 {
		t.Errorf("Posição esperada 1500ms após SeekTo, obtida %v", eng.Position())
	}
}

func longSong() *songfile.Song {
	return &songfile.Song{Timeline: []songfile.TimelineEvent{{TimeMS: 0, DurationMS: 5000}}}
}

func TestEnginePauseAndResume(t *testing.T) {
	eng := NewEngine(longSong())
	events := eng.Events()
	eng.Play()
	time.Sleep(40 * time.Millisecond)
	eng.Pause()
	paused := eng.Position()
	time.Sleep(60 * time.Millisecond)
	if got := eng.Position(); got != paused {
		t.Errorf("posição andou durante a pausa: %d -> %d", paused, got)
	}

	eng.Play()
	time.Sleep(40 * time.Millisecond)
	if got := eng.Position(); got <= paused || got > paused+55 {
		t.Errorf("posição após retomar = %d, esperado pouco acima de %d", got, paused)
	}
	eng.Stop()

	var last int64
	for ev := range events { // termina porque Stop fecha o canal
		if ev.CurrentTimeMS < last {
			t.Errorf("tempo voltou: %d depois de %d", ev.CurrentTimeMS, last)
		}
		last = ev.CurrentTimeMS
	}
}

func TestEngineStopWhilePausedClosesEvents(t *testing.T) {
	eng := NewEngine(longSong())
	eng.Play()
	eng.Pause()
	eng.Stop()
	eng.Stop() // repetir não pode causar panic
	for range eng.Events() {
	}
}

func TestEnginePlayAgainAfterStop(t *testing.T) {
	eng := NewEngine(longSong())
	eng.Play()
	eng.Stop()
	eng.Play()
	if _, ok := <-eng.Events(); !ok {
		t.Error("esperava eventos ao tocar de novo")
	}
	eng.Stop()
}

// Stop não pode travar mesmo que ninguém esteja lendo os eventos.
func TestEngineStopWithFullEventBuffer(t *testing.T) {
	eng := NewEngine(longSong())
	eng.Play()
	time.Sleep(1200 * time.Millisecond)
	done := make(chan struct{})
	go func() { eng.Stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Stop travou com o canal de eventos cheio")
	}
}

func TestEngineSeekWhilePlaying(t *testing.T) {
	eng := NewEngine(longSong())
	eng.Play()
	eng.SeekTo(2000)
	time.Sleep(40 * time.Millisecond)
	if got := eng.Position(); got < 2000 {
		t.Errorf("posição = %d, esperado a partir de 2000", got)
	}
	eng.Stop()
}

func TestEngineFollowsClock(t *testing.T) {
	// Áudio que começou 200ms atrasado e corre 10% mais devagar que o relógio do sistema.
	start := time.Now()
	audio := func() int64 { return max(0, (time.Since(start).Milliseconds()-200)*9/10) }
	eng := NewEngine(longSong())
	eng.SetClock(func() (int64, bool) { return audio(), true })
	eng.Play()

	var last int64
	for ev := range eng.Events() {
		if ev.CurrentTimeMS < last {
			t.Fatalf("tempo voltou: %d depois de %d", ev.CurrentTimeMS, last)
		}
		last = ev.CurrentTimeMS
		if last > 1500 {
			break
		}
	}
	if diff := eng.Position() - audio(); diff < -60 || diff > 60 {
		t.Errorf("letra %dms distante do áudio", diff)
	}
	eng.Stop()
}

func TestEngineKeepsGoingWithoutClockReference(t *testing.T) {
	eng := NewEngine(longSong())
	eng.SetClock(func() (int64, bool) { return 0, false })
	eng.Play()
	time.Sleep(100 * time.Millisecond)
	if eng.Position() < 50 {
		t.Errorf("posição parou em %dms sem referência de áudio", eng.Position())
	}
	eng.Stop()
}

// Um dispositivo de áudio que abre mas nunca toca não pode congelar a letra.
func TestEngineIgnoresStalledClock(t *testing.T) {
	eng := NewEngine(longSong())
	eng.SetClock(func() (int64, bool) { return 0, true })
	eng.Play()
	defer eng.Stop()
	go func() {
		for range eng.Events() {
		}
	}()
	time.Sleep(2 * time.Second)
	if got := eng.Position(); got > maxDriftMS+100 {
		t.Errorf("deveria esperar o áudio começar, mas já está em %dms", got)
	}
	time.Sleep(2 * time.Second)
	if got := eng.Position(); got < 700 {
		t.Errorf("letra congelada em %dms com o áudio travado", got)
	}
}
