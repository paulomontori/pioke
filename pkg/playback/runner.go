// Package playback conduz a reprodução ao vivo de uma música (TUI + áudio) e a exportação dela para um
// arquivo MP3 ou WAV. É a lógica compartilhada usada por todos os
// entrypoints de CLI do PioKe, para que não haja duas cópias divergentes do mesmo comportamento.
package playback

import (
	"fmt"
	"sync"
	"time"

	"pioke/pkg/audio"
	"pioke/pkg/engine"
	"pioke/pkg/model"
	"pioke/pkg/scoring"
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
	// GuideVolume é o volume da melodia guia em relação ao normal, de 1 a 100; 0 = 100.
	GuideVolume int
	// Transpose muda o tom, em semitons, e Speed a velocidade, em porcentagem da original (0 = 100);
	// ver Arrange.
	Transpose int
	Speed     int
	// LeadIn faz uma música cuja letra começa logo no início esperar uma contagem, com a letra na tela.
	LeadIn bool
	// SongFile é o caminho original da música, guardado nos metadados da gravação.
	SongFile string
}

// Render sintetiza o áudio completo da música. Pode levar alguns segundos em aparelhos modestos
// (ex: Raspberry Pi): não chame no loop de uma interface gráfica. Para tocar, use Stream.
func Render(s *model.Karaoke, opts Options) []byte { return Stream(s, opts).Bytes() }

// Stream começa a gerar o áudio da música em segundo plano. Espere WaitPlayable antes de Start.
func Stream(s *model.Karaoke, opts Options) *synth.Stream {
	synth.CountClick() // já deixa pronta a batida das contagens, para a primeira não atrasar
	if opts.NoGuide {
		return synth.StreamSong(s, opts.Timbre, 0)
	}
	gain := 1.0
	if opts.GuideVolume > 0 {
		gain = float64(opts.GuideVolume) / 100
	}
	return synth.StreamSong(s, opts.Timbre, gain)
}

// Session é uma música em reprodução, iniciada por Start.
type Session struct {
	song    *model.Karaoke
	sound   *synth.Stream
	opts    Options
	eng     *engine.Engine
	synth   *audio.Synth
	mic     *audio.MicRecorder // nil quando não está gravando
	done    chan struct{}
	stopped sync.Once
	discard bool // ver Discard

	// Preenchidos por Stop.
	stoppedAtMS int64 // onde a música foi interrompida, ou 0 se tocou até o fim
	recording   *Recording

	recordStart, playbackStart time.Time

	// lateStart percebe se o som demorou a começar. Só forwardEvents mexe nele, e só se lê depois
	// que done fecha.
	lateStart lateStart

	countdownStep time.Duration // cópia de countdownStep feita em Start

	pauseMu   sync.Mutex
	countdown chan struct{} // fechado para cancelar a contagem em andamento; nil fora dela

	voice scoring.VoiceMeter // ver VoicePitch

	countdownTicks chan int // leva a contagem à goroutine que alimenta o renderer
}

// resumeCountdown é a contagem mostrada antes de a música voltar da pausa ou começar (ver Options.LeadIn), um número a cada
// countdownStep, para quem canta se preparar.
const resumeCountdown = 3

var countdownStep = time.Second // variável só para os testes não esperarem

// Song retorna a música em reprodução.
func (s *Session) Song() *model.Karaoke { return s.song }

// SetVolume muda o volume de tudo o que toca, de 0 a 100, inclusive no meio da música.
func (s *Session) SetVolume(percent int) { s.synth.SetVolume(float64(percent) / 100) }

// HasMic informa se o microfone está gravando.
func (s *Session) HasMic() bool { return s.mic != nil }

// VoicePitch retorna a frequência que está sendo cantada agora; ok é false se não há voz ou microfone. Deve
// ser chamada de uma goroutine só.
func (s *Session) VoicePitch() (freqHz float64, ok bool) {
	if s.mic == nil {
		return 0, false
	}
	pcm := s.mic.Latest(s.voice.WindowSamples(synth.SampleRate))
	return s.voice.Hear(scoring.DecodePCM16Mono(pcm), synth.SampleRate)
}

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
	click := synth.CountClick()
	for n := resumeCountdown; n > 0; n-- {
		s.pauseMu.Lock()
		if s.countdown != cancel {
			s.pauseMu.Unlock()
			return
		}
		s.showCountdownLocked(n)
		s.synth.Click(click)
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
		if s.eng.State() != model.STOPPED { // o motor para sozinho no fim da música
			s.stoppedAtMS = max(s.eng.Position(), 1)
		}
		s.eng.Stop()
		s.synth.Stop()
		<-s.done
		if s.discard || stoppedBeforeSinging(s.song, s.stoppedAtMS) {
			s.sound.Cancel()
			if s.mic != nil {
				s.mic.Stop() // não há canto que valha guardar
			}
			return
		}
		if s.stoppedAtMS > 0 {
			s.sound.Cancel() // o que tocou já está pronto
		}
		s.recording = finishRecording(s.mic, s.recordStart, s.recordingOffsetMS(), s.stoppedAtMS, s.song, s.sound.Rendered(), s.opts)
	})
}

// Discard é Stop sem guardar a gravação, para uma música que vai recomeçar.
func (s *Session) Discard() {
	s.discard = true
	s.Stop()
}

// Recording retorna o canto a avaliar, ou nil se não houve gravação ou se não há o que avaliar (ver
// HasSinging; o arquivo de uma música sem letra é salvo mesmo assim). Numa música interrompida, vale o que foi cantado até ali. Só vale depois de Stop.
func (s *Session) Recording() *Recording {
	if !s.HasSinging() {
		return nil
	}
	return s.recording
}

// Scorable informa se a música vale nota: só as que têm letra para cantar e melodia para comparar.
func Scorable(s *model.Karaoke) bool {
	_, ok := s.FirstLyricMS()
	return ok && len(s.Melody) > 0
}

// HasSinging informa se a música vale nota (ver Scorable) e chegou a passar por alguma nota da melodia antes de ser interrompida.
// Só vale depois de Stop.
func (s *Session) HasSinging() bool {
	return Scorable(s.song) && !stoppedBeforeSinging(s.song, s.stoppedAtMS)
}

// Start inicia a reprodução de sound (ver Stream) + motor de sincronização (e, opcionalmente, a
// captura do microfone) sem bloquear: os eventos do motor são encaminhados para
// renderer.RenderTick em uma goroutine própria, então chamadas concorrentes ao renderer (ex: uma
// tela de GUI redesenhando a ~60fps) veem o estado mais recente sem precisar rodar sua própria
// máquina de estados.
//
// O som é gerado adiantado, e não nota a nota em tempo real: assim ele soa exatamente igual ao arquivo
// exportado, sem depender de um agendador em tempo real (sujeito a atraso de GC, troca de goroutine, jitter do
// SO) para acertar cada troca de nota.
func Start(s *model.Karaoke, renderer ui.Renderer, sound *synth.Stream, opts Options) *Session {
	// A captura do microfone começa antes da reprodução: o offset real entre os dois instantes
	// (que pode variar por causa da inicialização do dispositivo de captura) é medido e salvo,
	// em vez de assumir que os dois começam exatamente juntos.
	micRecorder, recordStart := startRecording(opts.Record)

	audioSynth := audio.NewSynth()
	eng := engine.NewEngine(s.DurationMS)
	eng.SetClock(audioSynth.PositionMS) // a letra segue o áudio, não um relógio à parte

	// Com a contagem inicial, a música nasce pausada: microfone, som e letra partem juntos no fim dela.
	leadIn := opts.LeadIn && needsLeadIn(s)
	var playbackStart time.Time
	if leadIn {
		playbackStart = recordStart
		if micRecorder != nil {
			micRecorder.SetPaused(true)
			playbackStart = recordStart.Add(time.Duration(micRecorder.PositionMS()) * time.Millisecond)
		}
		audioSynth.Prepare(sound.NewReader())
		eng.Prepare()
	} else {
		playbackStart = time.Now()
		audioSynth.Play(sound.NewReader())
		eng.Play()
	}

	session := &Session{
		song: s, sound: sound, opts: opts, eng: eng, synth: audioSynth, mic: micRecorder,
		done: make(chan struct{}), countdownTicks: make(chan int), countdownStep: countdownStep, recordStart: recordStart, playbackStart: playbackStart,
	}
	go session.forwardEvents(eng.Events(), renderer)
	if leadIn {
		session.TogglePause() // começa a contagem
	}
	return session
}

// Run inicializa a TUI e a reprodução (ver Start) para a música informada. Bloqueia até o
// encerramento da TUI. Retorna o canto gravado, se houver (ver Session.Recording).
func Run(s *model.Karaoke, termUI *tui.TerminalUI, opts Options) (*Recording, error) {
	opts.LeadIn = true
	var session *Session // definida antes de termUI.Run, que é quando teclas começam a chegar
	termUI.OnTogglePause(func() { session.TogglePause() })
	termUI.DisplayHeader(s)
	if err := termUI.Init(); err != nil {
		return nil, fmt.Errorf("erro ao inicializar TUI: %w", err)
	}

	sound := Stream(s, opts)
	sound.WaitPlayable()
	session = Start(s, termUI, sound, opts)

	go func() {
		<-session.Done()
		termUI.Close()
	}()

	runErr := termUI.Run()

	session.Stop()

	if runErr != nil {
		return nil, fmt.Errorf("erro na interface de terminal: %w", runErr)
	}
	return session.Recording(), nil
}
