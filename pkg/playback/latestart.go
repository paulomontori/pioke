package playback

import "time"

const (
	// lateStartStall é quanto tempo a posição do áudio precisa ficar parada, no começo da música,
	// para contar como dispositivo que ainda não começou a tocar. Bem acima do tamanho dos blocos em
	// que o áudio normalmente avança.
	lateStartStall = 150 * time.Millisecond
	// lateStartWindowMS limita a busca ao começo da música: depois disso, uma parada é uma falha
	// momentânea do áudio, não o início.
	lateStartWindowMS = 500
)

// lateStart descobre em que ponto da gravação a música começou a soar quando o dispositivo de áudio
// demora para ligar (até uns 2s em alguns sistemas). Nesse caso o driver engole o primeiro bloco e
// fica parado até o dispositivo começar: o instante em que a posição volta a andar é o início do
// som. Usar o instante em que a reprodução foi pedida deslocaria a gravação inteira.
type lateStart struct {
	started   bool
	audioPos  int64
	changedAt time.Time

	found    bool
	offsetMS int64
}

// pause avisa que a música foi pausada, para o tempo parado não contar como atraso do dispositivo.
func (l *lateStart) pause() { l.started = false }

// observe registra a posição do áudio e a da gravação, ambas em ms, no instante now.
func (l *lateStart) observe(now time.Time, audioPos, recordedMS int64) {
	if !l.started {
		l.started = true
		l.audioPos, l.changedAt = audioPos, now
		return
	}
	if audioPos == l.audioPos {
		return
	}
	if l.audioPos < lateStartWindowMS && now.Sub(l.changedAt) >= lateStartStall {
		l.found = true
		l.offsetMS = recordedMS
	}
	l.audioPos, l.changedAt = audioPos, now
}
