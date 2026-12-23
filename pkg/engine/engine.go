package engine

import (
	"sort"
	"sync"
	"time"

	"pioke/pkg/model"
	"pioke/pkg/songfile"
)

// Re-exporta ou mapeia os estados definidos em model para conveniência
const (
	STOPPED = model.STOPPED
	PLAYING = model.PLAYING
	PAUSED  = model.PAUSED
)

// tickInterval é a resolução de emissão de eventos do motor.
const tickInterval = 10 * time.Millisecond

// Engine gerencia o ciclo de vida e tempo real de reprodução da música.
//
// O canal de Events permanece aberto durante uma pausa e só é fechado quando a reprodução termina
// (Stop ou fim da música). Tocar de novo depois disso abre um canal novo: chame Events outra vez.
type Engine struct {
	song *songfile.Song

	mu         sync.Mutex
	state      model.PlaybackState
	positionMS int64
	eventsChan chan model.PlaybackEvent
	closed     bool // eventsChan já foi fechado

	// stopChan pede o encerramento da goroutine run atual; runDone avisa que ela saiu.
	stopChan chan struct{}
	runDone  chan struct{}

	// A posição durante a reprodução é basePos + tempo real decorrido desde baseTime, o que evita
	// drift por contagem de ticks.
	basePos  int64
	baseTime time.Time

	clock Clock
	// Último valor lido de clock e quando ele mudou, para perceber um clock travado.
	clockPos     int64
	clockMovedAt time.Time
}

// Clock informa a posição real da música em ms, tipicamente a do áudio que está tocando. ok é
// false quando não há referência disponível no momento.
type Clock func() (ms int64, ok bool)

// maxDriftMS é a diferença para o Clock a partir da qual a posição é corrigida de uma vez.
const maxDriftMS = 250

// clockStallTimeout é quanto tempo o Clock pode ficar parado antes de ser ignorado. Dispositivos de
// áudio levam até uns 2s para começar, e vale esperar por eles; mas um que não funciona nunca
// avança, e aí a letra precisa seguir sozinha pelo relógio do sistema.
const clockStallTimeout = 3 * time.Second

// SetClock faz o motor acompanhar clock em vez de só o relógio do sistema, para a letra não se
// afastar do áudio. Chame antes de Play.
func (e *Engine) SetClock(clock Clock) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.clock = clock
}

// syncToClockLocked aproxima a posição da informada pelo Clock. O áudio avança em blocos, então
// seguir seu valor exato faria a letra andar aos trancos: diferenças pequenas são corrigidas aos
// poucos, sobre o relógio do sistema, e só as grandes de uma vez.
func (e *Engine) syncToClockLocked() {
	if e.clock == nil {
		return
	}
	clockPos, ok := e.clock()
	if !ok {
		return
	}
	if clockPos != e.clockPos {
		e.clockPos = clockPos
		e.clockMovedAt = time.Now()
	} else if time.Since(e.clockMovedAt) > clockStallTimeout {
		return
	}
	drift := clockPos - e.currentPositionLocked()
	if drift > maxDriftMS || drift < -maxDriftMS {
		e.basePos += drift
	} else {
		e.basePos += drift / 20
	}
}

// NewEngine cria uma nova instância de Engine para a música informada
func NewEngine(s *songfile.Song) *Engine {
	return &Engine{
		song:       s,
		state:      model.STOPPED,
		eventsChan: make(chan model.PlaybackEvent, 100),
	}
}

// Events retorna o canal de leitura para eventos de reprodução
func (e *Engine) Events() <-chan model.PlaybackEvent {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.eventsChan
}

// State retorna o estado atual do motor de reprodução
func (e *Engine) State() model.PlaybackState {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state
}

// Position retorna a posição atual do tempo de reprodução em ms
func (e *Engine) Position() int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.positionMS
}

// Play inicia ou retoma a reprodução a partir da posição atual
func (e *Engine) Play() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state == model.PLAYING {
		return
	}
	if e.closed {
		e.eventsChan = make(chan model.PlaybackEvent, 100)
		e.closed = false
		e.positionMS = 0
	}
	e.state = model.PLAYING
	e.basePos = e.positionMS
	e.baseTime = time.Now()
	e.clockMovedAt = e.baseTime
	e.stopChan = make(chan struct{})
	e.runDone = make(chan struct{})

	go e.run(e.eventsChan, e.stopChan, e.runDone)
}

// Prepare deixa a música pausada no início, pronta para Play, e emite um evento com State PAUSED para a
// tela já mostrar o começo. Só tem efeito num motor que ainda não tocou.
func (e *Engine) Prepare() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state != model.STOPPED || e.closed {
		return
	}
	e.state = model.PAUSED
	e.runDone = make(chan struct{})
	close(e.runDone) // não há goroutine rodando para Stop esperar
	e.eventsChan <- model.PlaybackEvent{CurrentTimeMS: e.positionMS, ActiveEvent: e.activeEventAt(e.positionMS), State: model.PAUSED}
}

// Pause pausa a reprodução mantendo a posição atual, e emite um último evento com State PAUSED
func (e *Engine) Pause() {
	e.mu.Lock()
	if e.state != model.PLAYING {
		e.mu.Unlock()
		return
	}
	e.positionMS = max(e.currentPositionLocked(), e.positionMS)
	e.state = model.PAUSED
	close(e.stopChan)
	done := e.runDone
	e.mu.Unlock()
	<-done

	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state != model.PAUSED || e.closed {
		return
	}
	select {
	case e.eventsChan <- model.PlaybackEvent{CurrentTimeMS: e.positionMS, ActiveEvent: e.activeEventAt(e.positionMS), State: model.PAUSED}:
	default: // ninguém está lendo os eventos: não trava quem pediu a pausa
	}
}

// Stop encerra a reprodução, reinicia a posição e fecha o canal de eventos
func (e *Engine) Stop() {
	e.mu.Lock()
	if e.state == model.STOPPED {
		e.mu.Unlock()
		return
	}
	if e.state == model.PLAYING {
		close(e.stopChan)
	}
	e.state = model.STOPPED
	e.positionMS = 0
	done := e.runDone
	e.mu.Unlock()

	// Só fecha o canal depois que run saiu: ninguém mais pode estar enviando nele.
	<-done
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.closed && e.runDone == done {
		close(e.eventsChan)
		e.closed = true
	}
}

// SeekTo altera a posição atual da reprodução, em milissegundos
func (e *Engine) SeekTo(ms int64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.positionMS = ms
	e.basePos = ms
	e.baseTime = time.Now()
}

func (e *Engine) currentPositionLocked() int64 {
	return e.basePos + time.Since(e.baseTime).Milliseconds()
}

// run é executado em uma goroutine e emite eventos conforme a linha do tempo avança
func (e *Engine) run(events chan<- model.PlaybackEvent, stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()

	totalMS := e.song.TotalDurationMS()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
		}

		e.mu.Lock()
		if e.state != model.PLAYING {
			e.mu.Unlock()
			return
		}
		e.syncToClockLocked()
		pos := max(e.currentPositionLocked(), e.positionMS) // correções não fazem a letra voltar
		e.positionMS = pos
		e.mu.Unlock()

		select {
		case events <- model.PlaybackEvent{CurrentTimeMS: pos, ActiveEvent: e.activeEventAt(pos), State: model.PLAYING}:
		case <-stop:
			return
		}

		// Se ultrapassou o fim da música, encerra a reprodução
		if totalMS > 0 && pos >= totalMS+500 {
			e.mu.Lock()
			if e.state == model.PLAYING {
				e.state = model.STOPPED
				close(e.eventsChan)
				e.closed = true
			}
			e.mu.Unlock()
			return
		}
	}
}

// activeEventAt retorna o evento que está soando em pos, ou nil. Um evento permanece ativo durante
// toda a sua duração, e não só no tick em que começou, para que consumidores não confundam "nenhum
// evento novo" com "nada tocando".
func (e *Engine) activeEventAt(pos int64) *songfile.TimelineEvent {
	if e.song == nil {
		return nil
	}
	tl := e.song.Timeline
	i := sort.Search(len(tl), func(i int) bool { return tl[i].TimeMS > pos }) - 1
	if i < 0 {
		return nil
	}
	end := e.song.TotalDurationMS()
	switch {
	case tl[i].DurationMS > 0:
		end = tl[i].TimeMS + tl[i].DurationMS
	case i+1 < len(tl):
		end = tl[i+1].TimeMS
	}
	if pos >= end {
		return nil
	}
	return &tl[i]
}
