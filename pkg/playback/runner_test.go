package playback

import (
	"sync"
	"testing"
	"time"

	"pioke/pkg/model"
	"pioke/pkg/parser"
	"pioke/pkg/songfile"
	"pioke/pkg/synth"
	"pioke/pkg/ui"
)

// fakeRenderer é um ui.Renderer mínimo que só conta quantas vezes RenderTick foi chamado, usado
// pra verificar que Start encaminha os eventos do engine sem precisar de uma TUI/GUI real.
type fakeRenderer struct {
	mu    sync.Mutex
	ticks int
	last  ui.PlaybackEvent
}

func (f *fakeRenderer) Init() error                  { return nil }
func (f *fakeRenderer) DisplayHeader(*model.Karaoke) {}
func (f *fakeRenderer) Close() error                 { return nil }
func (f *fakeRenderer) RenderTick(e ui.PlaybackEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ticks++
	f.last = e
	return nil
}

func (f *fakeRenderer) tickCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ticks
}

func TestStartForwardsEventsAndStopStopsCleanly(t *testing.T) {
	s := parser.FromSong(&songfile.Song{
		Title:  "Teste",
		Artist: "Testador",
		Timeline: []songfile.TimelineEvent{
			{TimeMS: 0, DurationMS: 50, Lyric: "la"},
		},
	})

	renderer := &fakeRenderer{}
	opts := Options{Timbre: synth.TimbreAdditive, SongFile: "songs/teste.yaml"}
	session := Start(s, renderer, Stream(s, opts), opts)

	// Dá tempo pro engine (ticker de 10ms) emitir ao menos um evento antes de parar.
	time.Sleep(30 * time.Millisecond)
	session.Stop()

	select {
	case <-session.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("done não fechou após stop()")
	}

	if renderer.tickCount() == 0 {
		t.Error("esperava ao menos uma chamada a RenderTick antes de stop()")
	}
}

func TestStartWithoutRecordingDoesNotBlock(t *testing.T) {
	s := parser.FromSong(&songfile.Song{Title: "Vazia"})

	renderer := &fakeRenderer{}
	opts := Options{Timbre: synth.TimbreAdditive, SongFile: "songs/vazia.yaml"}
	session := Start(s, renderer, Stream(s, opts), opts)
	session.Stop()

	select {
	case <-session.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("done não fechou após stop() em música sem timeline")
	}
}

func (f *fakeRenderer) lastEvent() ui.PlaybackEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.last
}

func fastCountdown(t *testing.T) {
	old := countdownStep
	countdownStep = 60 * time.Millisecond
	t.Cleanup(func() { countdownStep = old })
}

func TestResumeCountsDown(t *testing.T) {
	fastCountdown(t)
	s := parser.FromSong(&songfile.Song{Title: "Pausa", Timeline: []songfile.TimelineEvent{{DurationMS: 20000, Lyric: "la"}}})
	renderer := &fakeRenderer{}
	session := Start(s, renderer, synth.NewStream(nil), Options{})
	defer session.Stop()
	time.Sleep(50 * time.Millisecond)
	session.TogglePause()
	time.Sleep(30 * time.Millisecond)
	paused := renderer.lastEvent()

	session.TogglePause()
	for want := 3; want > 0; want-- {
		time.Sleep(countdownStep / 2)
		got := renderer.lastEvent()
		if got.Countdown != want || !got.Paused || got.Position != paused.Position || got.Song == nil {
			t.Errorf("contagem %d: %+v", want, got)
		}
		time.Sleep(countdownStep / 2)
	}
	time.Sleep(60 * time.Millisecond)
	if got := renderer.lastEvent(); got.Paused || got.Countdown != 0 || got.Position <= paused.Position {
		t.Errorf("deveria ter voltado a tocar: %+v", got)
	}
}

func TestToggleDuringCountdownKeepsPaused(t *testing.T) {
	fastCountdown(t)
	s := parser.FromSong(&songfile.Song{Title: "Pausa", Timeline: []songfile.TimelineEvent{{DurationMS: 20000}}})
	renderer := &fakeRenderer{}
	session := Start(s, renderer, synth.NewStream(nil), Options{})
	defer session.Stop()
	time.Sleep(30 * time.Millisecond)
	session.TogglePause() // pausa
	session.TogglePause() // começa a contagem
	time.Sleep(20 * time.Millisecond)
	session.TogglePause() // desiste
	time.Sleep(5 * countdownStep)
	if got := renderer.lastEvent(); !got.Paused || got.Countdown != 0 {
		t.Errorf("deveria continuar pausada, sem contagem: %+v", got)
	}
}

func TestStopDuringCountdown(t *testing.T) {
	fastCountdown(t)
	s := parser.FromSong(&songfile.Song{Title: "Pausa", Timeline: []songfile.TimelineEvent{{DurationMS: 20000}}})
	renderer := &fakeRenderer{}
	session := Start(s, renderer, synth.NewStream(nil), Options{})
	session.TogglePause()
	session.TogglePause()
	session.Stop()
	ticks := renderer.tickCount()
	time.Sleep(5 * countdownStep)
	if renderer.tickCount() != ticks || session.eng.State() != model.STOPPED {
		t.Error("a música voltou a tocar depois de Stop")
	}
}

func TestTogglePauseFreezesAndResumes(t *testing.T) {
	fastCountdown(t)
	s := parser.FromSong(&songfile.Song{Title: "Pausa", Timeline: []songfile.TimelineEvent{{DurationMS: 20000, ChordStr: "C", Lyric: "la"}}})
	renderer := &fakeRenderer{}
	opts := Options{Timbre: synth.TimbreAdditive}
	session := Start(s, renderer, Stream(s, opts), opts)
	defer session.Stop()

	time.Sleep(100 * time.Millisecond)
	session.TogglePause()
	time.Sleep(50 * time.Millisecond)
	paused := renderer.lastEvent()
	if !paused.Paused || paused.Song == nil {
		t.Fatalf("a tela não foi avisada da pausa com a letra atual: %+v", paused)
	}
	time.Sleep(200 * time.Millisecond)
	if got := renderer.lastEvent(); got.Position != paused.Position || !got.Paused {
		t.Errorf("a música andou durante a pausa: %+v", got)
	}

	session.TogglePause()
	time.Sleep(resumeCountdown*countdownStep + 100*time.Millisecond)
	if got := renderer.lastEvent(); got.Paused || got.Position < paused.Position {
		t.Errorf("não retomou do ponto certo (%d): %+v", paused.Position, got)
	}
}

func TestStopWhilePaused(t *testing.T) {
	s := parser.FromSong(&songfile.Song{Title: "Pausa", Timeline: []songfile.TimelineEvent{{DurationMS: 20000}}})
	opts := Options{Timbre: synth.TimbreAdditive}
	session := Start(s, &fakeRenderer{}, Stream(s, opts), opts)
	session.TogglePause()
	session.Stop()
	session.Stop()
	session.TogglePause() // depois do fim, não pode religar nada
	select {
	case <-session.Done():
	default:
		t.Error("Done deveria estar fechado depois de Stop")
	}
}

func TestRecordingOfInterruptedSong(t *testing.T) {
	s := parser.FromSong(&songfile.Song{Title: "Curta", Timeline: []songfile.TimelineEvent{{DurationMS: 400, Syllables: []songfile.Syllable{
		{Text: "a", OffsetMS: 100, DurationMS: 100, Pitch: "C4"}, {Text: "b", OffsetMS: 200, DurationMS: 200, Pitch: "D4"},
	}}}})
	run := func(wait func(*Session)) *Session {
		session := Start(s, &fakeRenderer{}, synth.NewStream(nil), Options{})
		wait(session)
		session.Stop()
		session.recording = &Recording{Song: s} // sem microfone no teste
		return session
	}
	if session := run(func(*Session) {}); session.HasSinging() || session.Recording() != nil {
		t.Error("parada antes da primeira nota, não há o que avaliar")
	}
	middle := run(func(session *Session) {
		for session.eng.Position() < 210 {
			time.Sleep(time.Millisecond)
		}
	})
	if middle.Recording() == nil || middle.stoppedAtMS < 210 || middle.stoppedAtMS >= 400 {
		t.Errorf("parada no meio em %dms, deveria valer nota", middle.stoppedAtMS)
	}
	if end := run(func(session *Session) { <-session.Done() }); end.Recording() == nil || end.stoppedAtMS != 0 {
		t.Errorf("até o fim: parada em %dms", end.stoppedAtMS)
	}
}
