package audio

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"pioke/pkg/synth"

	"github.com/ebitengine/oto/v3"
)

// Synth representa a interface de saída de áudio: um player sobre o contexto Oto do processo que toca um
// buffer PCM pré-renderizado (o mesmo produzido por synth.RenderSequence para o WAV), em vez de
// sintetizar nota a nota em tempo real a partir de um agendador. Isso garante que a reprodução ao
// vivo soa exatamente como o arquivo exportado: sem risco de uma troca de nota deixar de ser
// amostrada por atraso do agendador em tempo real (GC, troca de goroutine, jitter do SO, etc.) —
// quem faz a temporização real é o próprio driver de áudio, lendo de um buffer já correto.
type Synth struct {
	ctx     *oto.Context
	player  *oto.Player
	source  *countingReader
	click   *oto.Player // batida das contagens (ver Click)
	volume  float64
	enabled bool

	mu sync.Mutex // protege click e volume
}

// countingReader conta quantos bytes o player já leu do PCM.
type countingReader struct {
	r    io.Reader
	read atomic.Int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.read.Add(int64(n))
	return n, err
}

var audioDebug = os.Getenv("PIOKE_AUDIO_DEBUG") != ""

// otoContext cria, na primeira chamada, o único contexto Oto do processo e o reaproveita nas
// seguintes. O Oto só permite um contexto por processo: criar um por música fazia toda reprodução
// depois da primeira (ex: a segunda música escolhida na GUI) ficar muda.
var otoContext = sync.OnceValues(func() (*oto.Context, error) {
	ctx, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:   synth.SampleRate,
		ChannelCount: synth.ChannelCount,
		Format:       oto.FormatSignedInt16LE,
	})
	if err != nil {
		return nil, err
	}
	<-ready
	return ctx, nil
})

// NewSynth prepara uma saída de áudio sobre o contexto Oto compartilhado do processo. Pode ser
// chamada uma vez por música. Chame Play para iniciar a reprodução de um buffer PCM.
func NewSynth() *Synth {
	ctx, err := otoContext()
	if err != nil {
		fmt.Printf("[AUDIO ENGINE] Aviso: Dispositivo de áudio indisponível: %v\n", err)
		return &Synth{enabled: false}
	}
	return &Synth{ctx: ctx, enabled: true, volume: 1}
}

// Play inicia a reprodução do buffer PCM estéreo 16-bit informado — tipicamente
// synth.RenderSequence(segments), a mesma sequência determinística usada na gravação WAV.
func (s *Synth) Play(pcm []byte) {
	s.Prepare(pcm)
	s.Resume()
}

// Prepare deixa o buffer pronto para tocar; Resume dá a partida.
func (s *Synth) Prepare(pcm []byte) {
	if !s.enabled || len(pcm) == 0 {
		return
	}

	s.source = &countingReader{r: bytes.NewReader(pcm)}
	player := s.ctx.NewPlayer(s.source)
	player.SetVolume(s.volume)
	s.player = player

	if audioDebug {
		go func() {
			for i := 0; i < 30; i++ {
				time.Sleep(time.Second)
				fmt.Printf("[AUDIO DEBUG t=%ds] IsPlaying=%v BufferedSize=%d Err=%v Volume=%v\n",
					i+1, player.IsPlaying(), player.BufferedSize(), player.Err(), player.Volume())
			}
		}()
	}
}

// PositionMS retorna quantos milissegundos do PCM já saíram para o driver de áudio. ok é false
// quando não há áudio tocando (sem dispositivo, com o dispositivo em erro, ou o PCM já acabou), e aí a posição não serve de
// referência de tempo.
func (s *Synth) PositionMS() (ms int64, ok bool) {
	if s.player == nil || s.ctx.Err() != nil || !s.player.IsPlaying() {
		return 0, false
	}
	// O que o player leu mas ainda guarda no buffer não foi tocado.
	played := max(s.source.read.Load()-int64(s.player.BufferedSize()), 0)
	const bytesPerSecond = synth.SampleRate * synth.ChannelCount * synth.BytesPerSample
	return played * 1000 / bytesPerSecond, true
}

// Pause suspende a reprodução em andamento, se houver; Resume continua do mesmo ponto.
func (s *Synth) Pause() {
	if s.player != nil {
		s.player.Pause()
	}
}

// Resume continua uma reprodução suspensa por Pause ou começa a preparada por Prepare.
func (s *Synth) Resume() {
	if s.player != nil {
		s.player.Play()
	}
}

// SetVolume muda o volume da reprodução em andamento, de 0 a 1.
func (s *Synth) SetVolume(v float64) {
	s.mu.Lock()
	s.volume = v
	s.mu.Unlock()
	if s.player != nil {
		s.player.SetVolume(v)
	}
}

// Click toca um som curto por fora da música, que pode estar pausada, no mesmo volume dela.
func (s *Synth) Click(pcm []byte) {
	if !s.enabled || len(pcm) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.click = s.ctx.NewPlayer(bytes.NewReader(pcm)) // guardado para não ser descartado antes de soar
	s.click.SetVolume(s.volume)
	s.click.Play()
}

// Stop encerra a reprodução em andamento, se houver.
func (s *Synth) Stop() {
	if s.player != nil {
		s.player.Pause()
	}
}
