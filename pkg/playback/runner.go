// Package playback conduz a reprodução ao vivo de uma música (TUI + áudio) e, opcionalmente,
// grava o resultado sintetizado em um arquivo MP3 ou WAV. É a lógica compartilhada usada por todos os
// entrypoints de CLI do PioKe, para que não haja duas cópias divergentes do mesmo comportamento.
package playback

import (
	"fmt"
	"sync"
	"time"

	"pioke/pkg/audio"
	"pioke/pkg/engine"
	"pioke/pkg/model"
	"pioke/pkg/synth"
	"pioke/pkg/ui"
	"pioke/pkg/ui/tui"
)

// Options reúne as escolhas de quem toca uma música.
type Options struct {
	// Timbre é o motor de síntese usado (ver synth.Timbre).
	Timbre synth.Timbre
	// Record captura o microfone durante a reprodução e salva em recordings/ (ver RecordingMeta),
	// para avaliar o canto depois.
	Record bool
	// NoGuide toca só o acompanhamento, sem a melodia guia (ver synth.RenderBackingWithTimbre).
	NoGuide bool
	// SongFile é o caminho original da música, guardado nos metadados da gravação.
	SongFile string
}

// Render sintetiza o áudio completo da música. Pode levar alguns segundos em aparelhos modestos
// (ex: Raspberry Pi): não chame no loop de uma interface gráfica.
func Render(s *model.Song, opts Options) []byte {
	if opts.NoGuide {
		return synth.RenderBackingWithTimbre(s, opts.Timbre)
	}
	return synth.RenderSongWithTimbre(s, opts.Timbre)
}

// Session é uma música em reprodução, iniciada por Start.
type Session struct {
	song    *model.Song
	pcm     []byte
	opts    Options
	eng     *engine.Engine
	synth   *audio.Synth
	mic     *audio.MicRecorder // nil quando não está gravando
	done    chan struct{}
	stopped sync.Once

	// Preenchidos por Stop.
	completed bool
	recording *Recording

	recordStart, playbackStart time.Time

	// lateStart percebe se o som demorou a começar. Só forwardEvents mexe nele, e só se lê depois
	// que done fecha.
	lateStart lateStart

	countdownStep time.Duration // cópia de countdownStep feita em Start

	pauseMu   sync.Mutex
	countdown chan struct{} // fechado para cancelar a contagem em andamento; nil fora dela

	countdownTicks chan int // leva a contagem à goroutine que alimenta o renderer
}

// resumeCountdown é a contagem mostrada antes de a música voltar da pausa, um número a cada
// countdownStep, para quem canta se preparar.
const resumeCountdown = 3

var countdownStep = time.Second // variável só para os testes não esperarem

// Song retorna a música em reprodução.
func (s *Session) Song() *model.Song { return s.song }

// Done retorna um canal fechado quando a reprodução termina, por ter chegado ao fim da música ou
// por Stop.
func (s *Session) Done() <-chan struct{} { return s.done }

// TogglePause pausa a música ou, se ela já está pausada, a retoma do mesmo ponto depois de uma
// contagem regressiva. Som, letra e gravação do microfone param e voltam juntos. Chamada durante a
// contagem, cancela a volta e mantém a pausa. Não faz nada se a música já terminou.
func (s *Session) TogglePause() {
	s.pauseMu.Lock()
	defer s.pauseMu.Unlock()
	if s.countdown != nil {
		s.cancelCountdownLocked()
		s.showCountdownLocked(0)
		return
	}
	switch s.eng.State() {
	case model.PLAYING:
		s.synth.Pause()
		if s.mic != nil {
			s.mic.SetPaused(true)
		}
		s.eng.Pause()
	case model.PAUSED:
		s.countdown = make(chan struct{})
		go s.resumeAfterCountdown(s.countdown)
	}
}

func (s *Session) resumeAfterCountdown(cancel chan struct{}) {
	for n := resumeCountdown; n > 0; n-- {
		s.pauseMu.Lock()
		if s.countdown != cancel {
			s.pauseMu.Unlock()
			return
		}
		s.showCountdownLocked(n)
		s.pauseMu.Unlock()

		select {
		case <-cancel:
			return
		case <-time.After(s.countdownStep):
		}
	}

	s.pauseMu.Lock()
	defer s.pauseMu.Unlock()
	if s.countdown != cancel {
		return
	}
	s.countdown = nil
	if s.mic != nil {
		s.mic.SetPaused(false)
	}
	s.synth.Resume()
	s.eng.Play()
}

func (s *Session) cancelCountdownLocked() {
	if s.countdown != nil {
		close(s.countdown)
		s.countdown = nil
	}
}

func (s *Session) showCountdownLocked(n int) {
	select {
	case s.countdownTicks <- n:
	case <-s.done:
	}
}

// recordingOffsetMS retorna o ponto da gravação que corresponde ao início da música.
func (s *Session) recordingOffsetMS() int64 {
	if s.lateStart.found {
		return s.lateStart.offsetMS
	}
	return s.playbackStart.Sub(s.recordStart).Milliseconds()
}

// forwardEvents repassa ao renderer os eventos do motor e a contagem da volta da pausa, até o motor
// encerrar. Tudo passa por aqui para o renderer nunca receber os dois fora de ordem.
func (s *Session) forwardEvents(events <-chan model.PlaybackEvent, renderer ui.Renderer) {
	defer close(s.done)
	last := ui.PlaybackEvent{Song: s.song}
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				return
			}
			last.Current = ev.ActiveEvent
			last.Position = ev.CurrentTimeMS
			last.Paused = ev.State == model.PAUSED
			if last.Paused {
				s.lateStart.pause()
			} else {
				last.Countdown = 0
				if s.mic != nil {
					if pos, ok := s.synth.PositionMS(); ok {
						s.lateStart.observe(time.Now(), pos, s.mic.PositionMS())
					}
				}
			}
		case n := <-s.countdownTicks:
			last.Paused = true
			last.Countdown = n
		}
		_ = renderer.RenderTick(last)
	}
}

// Stop encerra motor, áudio e gravação, e deve ser chamada mesmo se a música já terminou sozinha,
// para garantir que a gravação (se houver) seja salva. Depois que retorna, o renderer não recebe
// mais eventos desta música. Chamadas repetidas não têm efeito.
func (s *Session) Stop() {
	s.stopped.Do(func() {
		s.pauseMu.Lock()
		defer s.pauseMu.Unlock()
		s.cancelCountdownLocked()
		s.completed = s.eng.State() == model.STOPPED // o motor para sozinho no fim da música
		s.eng.Stop()
		s.synth.Stop()
		<-s.done
		s.recording = finishRecording(s.mic, s.recordStart, s.recordingOffsetMS(), s.song, s.pcm, s.opts)
	})
}

// FinishedRecording retorna o canto gravado se a música tocou até o fim, ou nil se não houve gravação
// ou a música foi interrompida: avaliar uma música pela metade daria uma nota injusta. Só vale
// depois de Stop.
func (s *Session) FinishedRecording() *Recording {
	if !s.completed {
		return nil
	}
	return s.recording
}

// Start inicia a reprodução de pcm (ver Render) + motor de sincronização (e, opcionalmente, a
// captura do microfone) sem bloquear: os eventos do motor são encaminhados para
// renderer.RenderTick em uma goroutine própria, então chamadas concorrentes ao renderer (ex: uma
// tela de GUI redesenhando a ~60fps) veem o estado mais recente sem precisar rodar sua própria
// máquina de estados.
//
// A reprodução ao vivo toca o mesmo buffer PCM pré-renderizado que é gravado no WAV, em vez de
// sintetizar nota a nota em tempo real: assim ela soa exatamente igual ao arquivo exportado, sem
// depender de um agendador em tempo real (sujeito a atraso de GC, troca de goroutine, jitter do SO)
// para acertar cada troca de nota.
func Start(s *model.Song, renderer ui.Renderer, pcm []byte, opts Options) *Session {
	// A captura do microfone começa antes da reprodução: o offset real entre os dois instantes
	// (que pode variar por causa da inicialização do dispositivo de captura) é medido e salvo,
	// em vez de assumir que os dois começam exatamente juntos.
	micRecorder, recordStart := startRecording(opts.Record)

	audioSynth := audio.NewSynth()
	playbackStart := time.Now()
	audioSynth.Play(pcm)

	eng := engine.NewEngine(s)
	eng.SetClock(audioSynth.PositionMS) // a letra segue o áudio, não um relógio à parte
	eng.Play()

	session := &Session{
		song: s, pcm: pcm, opts: opts, eng: eng, synth: audioSynth, mic: micRecorder,
		done: make(chan struct{}), countdownTicks: make(chan int), countdownStep: countdownStep, recordStart: recordStart, playbackStart: playbackStart,
	}
	go session.forwardEvents(eng.Events(), renderer)
	return session
}

// Run inicializa a TUI e a reprodução (ver Start) para a música informada. Bloqueia até o
// encerramento da TUI. Se outputFile não for vazio, grava o mesmo áudio sintetizado nele ao
// final, em MP3 ou WAV conforme a extensão. Retorna o canto gravado, se houver (ver Session.FinishedRecording).
func Run(s *model.Song, termUI *tui.TerminalUI, outputFile string, opts Options) (*Recording, error) {
	var session *Session // definida antes de termUI.Run, que é quando teclas começam a chegar
	termUI.OnTogglePause(func() { session.TogglePause() })
	termUI.DisplayHeader(s)
	if err := termUI.Init(); err != nil {
		return nil, fmt.Errorf("erro ao inicializar TUI: %w", err)
	}

	pcm := Render(s, opts)
	session = Start(s, termUI, pcm, opts)

	go func() {
		<-session.Done()
		termUI.Close()
	}()

	runErr := termUI.Run()

	session.Stop()

	if runErr != nil {
		return nil, fmt.Errorf("erro na interface de terminal: %w", runErr)
	}
	recording := session.FinishedRecording()
	if outputFile == "" {
		return recording, nil
	}

	if len(pcm) == 0 {
		fmt.Println("\nNenhum áudio gerado para gravar.")
		return recording, nil
	}

	if err := audio.Export(outputFile, pcm, synth.SampleRate, s.Title, s.Artist); err != nil {
		return recording, fmt.Errorf("erro ao salvar arquivo de áudio: %w", err)
	}
	fmt.Printf("\nÁudio gravado com sucesso em: %s\n", outputFile)
	return recording, nil
}
