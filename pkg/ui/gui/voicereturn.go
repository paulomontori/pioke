package gui

import (
	"log"

	"pioke/pkg/audio"
	"pioke/pkg/model"
	"pioke/pkg/voice"
)

// voiceReturn liga e desliga o retorno da voz conforme as configurações. Abrir e fechar aparelhos de som leva
// uma fração de segundo, então acontece fora do loop da janela.
type voiceReturn struct {
	controls *voice.Controls
	monitor  *audio.Monitor // nil desligado
	on       bool           // como monitor está, ou como vai ficar
	output   string
	busy     chan voiceSwitched // nil sem troca em andamento
	failed   bool

	scaleOf *model.Karaoke // música cuja escala está em scale
	scale   [12]bool
}

type voiceSwitched struct {
	monitor *audio.Monitor
	err     error
}

func newVoiceReturn() *voiceReturn { return &voiceReturn{controls: voice.NewControls()} }

// apply deixa o retorno como em s; chamada a cada quadro. Depois de um erro, só tenta de novo quando a pessoa
// muda o efeito ou a saída.
func (v *voiceReturn) apply(s, before Settings) {
	v.controls.SetEffect(s.Effect)
	v.controls.SetVolume(float64(s.VoiceVolume) / 100)
	if v.busy != nil {
		select {
		case done := <-v.busy:
			v.busy, v.monitor, v.failed = nil, done.monitor, done.err != nil
			if done.err != nil {
				log.Print(done.err)
			}
		default:
			return
		}
	}
	if s.Effect != before.Effect {
		v.failed = false
	}
	on := s.Effect != voice.Off
	if on == v.on && (!on || s.VoiceOutput == v.output) && !(on && v.monitor == nil && !v.failed) {
		return
	}
	old := v.monitor
	v.on, v.output, v.monitor, v.failed = on, s.VoiceOutput, nil, false
	v.busy = make(chan voiceSwitched, 1)
	go func(ch chan<- voiceSwitched, output string) {
		if old != nil {
			old.Stop()
		}
		var done voiceSwitched
		if on {
			done.monitor, done.err = audio.StartMonitor(v.controls, output)
		}
		ch <- done
	}(v.busy, s.VoiceOutput)
}

// close desliga o retorno e espera.
func (v *voiceReturn) close() {
	if v.busy != nil {
		v.monitor = (<-v.busy).monitor
		v.busy = nil
	}
	if v.monitor != nil {
		v.monitor.Stop()
		v.monitor = nil
	}
}

const (
	// A voz pode vir um pouco atrasada ou adiantada em relação à nota.
	targetBeforeMS = 80
	targetAfterMS  = 250
)

// follow aponta a afinação para as notas de song em torno de posMS; song nil é sem música.
func (v *voiceReturn) follow(song *model.Karaoke, posMS int64) {
	if song == nil {
		v.controls.SetTarget(voice.Target{})
		return
	}
	if song != v.scaleOf {
		v.scaleOf, v.scale = song, scaleOf(song)
	}
	t := voice.Target{Scale: v.scale}
	for _, n := range song.Melody {
		if n.StartMS <= posMS+targetBeforeMS && n.StartMS+n.DurationMS >= posMS-targetAfterMS {
			t.Notes = append(t.Notes, n.Key)
		}
	}
	v.controls.SetTarget(t)
}

// scaleOf retorna as notas que a melodia usa ou, sem melodia, as que o acompanhamento usa.
func scaleOf(song *model.Karaoke) (scale [12]bool) {
	add := func(notes []model.Note) {
		for _, n := range notes {
			scale[((n.Key%12)+12)%12] = true
		}
	}
	add(song.Melody)
	if len(song.Melody) == 0 {
		for _, t := range song.Tracks {
			if !t.Drums {
				add(t.Notes)
			}
		}
	}
	return scale
}
