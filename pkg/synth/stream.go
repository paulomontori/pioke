package synth

import (
	"io"
	"log"
	"sync"
	"time"

	"pioke/pkg/model"
)

const bytesPerFrame = ChannelCount * BytesPerSample

// Stream é o som de uma música, em PCM estéreo de 16 bits, que pode ser tocado enquanto o resto ainda é
// gerado. O resultado não depende de quando é lido: tocar e exportar dão exatamente o mesmo som.
type Stream struct {
	mu        sync.Mutex
	changed   *sync.Cond
	pcm       []byte // já do tamanho final; só pcm[:ready] vale
	ready     int
	done      bool
	cancelled bool
	started   time.Time // quando o primeiro trecho ficou pronto a ser gerado
}

func newStream() *Stream {
	st := &Stream{}
	st.changed = sync.NewCond(&st.mu)
	return st
}

// NewStream embrulha um som já pronto.
func NewStream(pcm []byte) *Stream {
	st := newStream()
	st.pcm, st.ready, st.done = pcm, len(pcm), true
	return st
}

// StreamSong começa a gerar o som da música em segundo plano. guideGain é o volume da melodia guia, de 0 (só o
// acompanhamento, ver RenderBackingWithTimbre) a 1.
func StreamSong(s *model.Karaoke, timbre Timbre, guideGain float64) *Stream {
	st := newStream()
	go func() {
		if timbre == TimbreReal {
			err := st.renderReal(s, guideGain)
			if err == nil {
				return
			}
			log.Printf("timbre %s indisponível, usando %s: %v", TimbreReal, TimbreAdditive, err)
		}
		// Os timbres leves são gerados linha por linha, e não do começo ao fim: ficam prontos de uma vez.
		pcm := renderLight(s, timbre, guideGain)
		st.begin(len(pcm))
		copy(st.pcm, pcm)
		st.advance(len(pcm))
		st.finish()
	}()
	return st
}

func (st *Stream) begin(size int) {
	pcm := make([]byte, size)
	st.mu.Lock()
	defer st.mu.Unlock()
	st.pcm, st.started = pcm, time.Now()
	st.changed.Broadcast()
}

// advance informa que mais n bytes ficaram prontos, e retorna false se ninguém mais quer o som.
func (st *Stream) advance(n int) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.ready += n
	st.changed.Broadcast()
	return !st.cancelled
}

func (st *Stream) finish() {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.done = true
	st.changed.Broadcast()
}

// Cancel interrompe a geração. O que já estava pronto continua valendo.
func (st *Stream) Cancel() {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.cancelled = true
	st.changed.Broadcast()
}

// Bytes espera a música inteira ficar pronta e retorna o som.
func (st *Stream) Bytes() []byte {
	st.mu.Lock()
	defer st.mu.Unlock()
	for !st.done && !st.cancelled {
		st.changed.Wait()
	}
	return st.pcm[:st.ready]
}

// Rendered retorna o que já está pronto, sem esperar.
func (st *Stream) Rendered() []byte {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.pcm[:st.ready]
}

const (
	// minLead é quanto som precisa estar pronto antes de começar a tocar, para cobrir as oscilações da
	// máquina.
	minLead = 4 * time.Second
	// minMeasure é o mínimo gerado para medir a velocidade da máquina.
	minMeasure = 2 * time.Second
	// paceMargin é a folga exigida: gerar o resto precisa levar bem menos que tocá-lo, porque durante a
	// música a máquina também desenha a tela e ouve o microfone.
	paceMargin = 1.6
)

// WaitPlayable espera até dar para tocar a música do começo ao fim sem o som faltar: um pequeno trecho, numa
// máquina que gera o som mais rápido do que ele toca, ou mais, numa lenta. Retorna false se foi cancelada.
func (st *Stream) WaitPlayable() bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	for !st.done && !st.cancelled && !st.playableLocked() {
		st.changed.Wait()
	}
	return !st.cancelled
}

func (st *Stream) playableLocked() bool {
	if st.started.IsZero() {
		return false
	}
	return playable(duration(st.ready), duration(len(st.pcm)), time.Since(st.started))
}

// playable decide se ready já basta para começar uma música que dura total, tendo levado spent para gerá-lo.
func playable(ready, total, spent time.Duration) bool {
	if ready < min(minMeasure, total) {
		return false
	}
	left := total - ready
	needed := time.Duration(float64(left) * float64(spent) / float64(ready) * paceMargin)
	// Enquanto toca, o resto é gerado: só o que passar da duração da música precisa estar pronto antes.
	return ready >= minLead && needed <= total || left == 0
}

func duration(bytes int) time.Duration {
	return time.Duration(bytes/bytesPerFrame) * time.Second / SampleRate
}

// NewReader lê o som desde o começo. Se a leitura alcança o que está pronto, Read retorna 0 bytes, e não
// espera: o tocador faz silêncio e continua do mesmo ponto quando houver mais.
func (st *Stream) NewReader() io.Reader { return &streamReader{st: st} }

type streamReader struct {
	st  *Stream
	pos int
}

func (r *streamReader) Read(p []byte) (int, error) {
	r.st.mu.Lock()
	n := copy(p, r.st.pcm[r.pos:r.st.ready])
	r.pos += n
	ended := (r.st.done || r.st.cancelled) && r.pos == r.st.ready
	r.st.mu.Unlock()
	switch {
	case n > 0:
		return n, nil
	case ended:
		return 0, io.EOF
	}
	time.Sleep(2 * time.Millisecond) // quem lê costuma tentar de novo na hora
	return 0, nil
}
