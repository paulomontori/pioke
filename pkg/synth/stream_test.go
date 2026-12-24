package synth

import (
	"bytes"
	"io"
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"pioke/pkg/model"
)

// longSong tem um acompanhamento constante e um trecho bem mais cheio perto do fim.
func longSong() *model.Karaoke {
	k := &model.Karaoke{Title: "T", DurationMS: 30000}
	quiet := model.Track{Program: 25}
	for i := range int64(60) {
		quiet.Notes = append(quiet.Notes, model.Note{StartMS: i * 500, DurationMS: 450, Key: 50 + int(i%12), Velocity: 60, Syllable: -1})
	}
	loud := model.Track{Program: 49}
	for i := range 8 {
		loud.Notes = append(loud.Notes, model.Note{StartMS: 24000, DurationMS: 2000, Key: 48 + 3*i, Velocity: 120, Syllable: -1})
	}
	k.Tracks = []model.Track{quiet, loud}
	return k
}

func pcmPeak(pcm []byte) float64 {
	peak := 0.0
	for _, v := range samplesOf(pcm) {
		peak = max(peak, math.Abs(float64(v)))
	}
	return peak / math.MaxInt16
}

// Quem toca lê o som em pedaços, enquanto ele é gerado, e precisa receber o mesmo que vai para o arquivo.
func TestStreamMatchesExport(t *testing.T) {
	s := longSong()
	for _, timbre := range Timbres {
		st := StreamSong(s, timbre, 1)
		if !st.WaitPlayable() {
			t.Fatal("não foi cancelada")
		}
		var played bytes.Buffer
		r, buf := st.NewReader(), make([]byte, 5000)
		for {
			n, err := r.Read(buf)
			played.Write(buf[:n])
			if err == io.EOF {
				break
			}
		}
		if !bytes.Equal(played.Bytes(), RenderSongMix(s, timbre, 1)) {
			t.Errorf("%s: o que tocou difere do exportado", timbre)
		}
	}
}

// O volume é decidido antes de a parte mais alta ser gerada, e mesmo assim precisa caber nela.
func TestVolumeFitsTheLoudestPart(t *testing.T) {
	pcm := RenderSongMix(longSong(), TimbreReal, 1)
	if peak := pcmPeak(pcm); peak < 0.6 || peak > limiterCeiling+0.001 {
		t.Errorf("pico em %.2f", peak)
	}
}

func TestLimiterNeverClips(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	const blocks = 200
	left, right := make([]float32, blocks*limiterBlock), make([]float32, blocks*limiterBlock)
	level := 0.3
	for i := range left {
		if i%1700 == 0 {
			level = math.Pow(r.Float64(), 3) * 4
		}
		left[i], right[i] = float32(level*(2*r.Float64()-1)), float32(level*(2*r.Float64()-1))
	}
	l := newLimiter(0.85)
	at := func(b int) (a, c []float32) {
		return left[b*limiterBlock : (b+1)*limiterBlock], right[b*limiterBlock : (b+1)*limiterBlock]
	}
	allowed := l.allowed(at(0))
	previous := l.gain
	for b := range blocks {
		next := math.Inf(1)
		if b+1 < blocks {
			next = l.allowed(at(b + 1))
		}
		a, c := at(b)
		if b > 0 && math.Abs(min(l.last, allowed)-previous) > 1e-9 {
			t.Fatalf("bloco %d: o volume salta de %.3f para %.3f", b, previous, allowed)
		}
		l.apply(a, c, allowed, next)
		previous = l.last
		for i := range a {
			if v := max(a[i], -a[i], c[i], -c[i]); v > limiterCeiling+1e-5 {
				t.Fatalf("bloco %d: amostra em %.3f", b, v)
			}
		}
		allowed = next
	}
}

func TestPlayable(t *testing.T) {
	const s = time.Second
	for _, tc := range []struct {
		name                string
		ready, total, spent time.Duration
		want                bool
	}{
		{"máquina rápida, ainda medindo", 1 * s, 200 * s, s / 50, false},
		{"máquina rápida", 4 * s, 200 * s, s / 10, true},
		{"gera no dobro da velocidade", 4 * s, 200 * s, 2 * s, true},
		{"gera na velocidade em que toca", 4 * s, 200 * s, 4 * s, false},
		{"gera na velocidade em que toca, com folga", 80 * s, 200 * s, 80 * s, true},
		{"metade da velocidade", 80 * s, 200 * s, 160 * s, false},
		{"metade da velocidade, quase pronta", 140 * s, 200 * s, 280 * s, true},
		{"música curta pronta", 1 * s, 1 * s, s, true},
	} {
		if got := playable(tc.ready, tc.total, tc.spent); got != tc.want {
			t.Errorf("%s: %t", tc.name, got)
		}
	}
}

// Se o som atrasa, o tocador recebe zero bytes sem erro, e o fim só vem quando tudo foi lido.
func TestReaderWaitsForSlowSound(t *testing.T) {
	st := newStream()
	r, buf := st.NewReader(), make([]byte, 8)
	expect := func(n int, err error) {
		t.Helper()
		if gotN, gotErr := r.Read(buf); gotN != n || gotErr != err {
			t.Fatalf("leu %d bytes e erro %v, esperado %d e %v", gotN, gotErr, n, err)
		}
	}
	expect(0, nil)
	st.begin(12)
	expect(0, nil)
	st.advance(8)
	expect(8, nil)
	expect(0, nil)
	st.advance(4)
	st.finish()
	expect(4, nil)
	expect(0, io.EOF)
}

func TestCancelStopsRendering(t *testing.T) {
	s := longSong()
	s.DurationMS = 30 * 60 * 1000
	st := StreamSong(s, TimbreReal, 1)
	st.WaitPlayable()
	st.Cancel()
	if st.WaitPlayable() {
		t.Error("cancelada, não é para tocar")
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		st.mu.Lock()
		done := st.done
		st.mu.Unlock()
		if done {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("a geração não parou")
		}
		time.Sleep(time.Millisecond)
	}
	if got := len(st.Rendered()); got == 0 || got == len(st.pcm) {
		t.Errorf("%d de %d bytes prontos", got, len(st.pcm))
	}
}
