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

// longSong has a constant accompaniment and a much fuller part near the end.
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

// Whoever plays reads the sound in pieces, while it is being generated, and must get the same as
// what goes to the file.
func TestStreamMatchesExport(t *testing.T) {
	s := longSong()
	for _, timbre := range Timbres {
		st := StreamSong(s, timbre, 1)
		if !st.WaitPlayable() {
			t.Fatal("it was not cancelled")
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
			t.Errorf("%s: what played differs from what was exported", timbre)
		}
	}
}

// The volume is decided before the loudest part is generated, and it still has to fit it.
func TestVolumeFitsTheLoudestPart(t *testing.T) {
	pcm := RenderSongMix(longSong(), TimbreReal, 1)
	if peak := pcmPeak(pcm); peak < 0.6 || peak > limiterCeiling+0.001 {
		t.Errorf("peak at %.2f", peak)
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
			t.Fatalf("block %d: the volume jumps from %.3f to %.3f", b, previous, allowed)
		}
		l.apply(a, c, allowed, next)
		previous = l.last
		for i := range a {
			if v := max(a[i], -a[i], c[i], -c[i]); v > limiterCeiling+1e-5 {
				t.Fatalf("block %d: sample at %.3f", b, v)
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
		{"fast machine, still measuring", 1 * s, 200 * s, s / 50, false},
		{"fast machine", 4 * s, 200 * s, s / 10, true},
		{"generates at twice the speed", 4 * s, 200 * s, 2 * s, true},
		{"generates at the speed it plays", 4 * s, 200 * s, 4 * s, false},
		{"generates at the speed it plays, with slack", 80 * s, 200 * s, 80 * s, true},
		{"half the speed", 80 * s, 200 * s, 160 * s, false},
		{"half the speed, almost ready", 140 * s, 200 * s, 280 * s, true},
		{"short song, ready", 1 * s, 1 * s, s, true},
	} {
		if got := playable(tc.ready, tc.total, tc.spent); got != tc.want {
			t.Errorf("%s: %t", tc.name, got)
		}
	}
}

// If the sound is late, the player gets zero bytes without an error, and the end only comes when
// everything has been read.
func TestReaderWaitsForSlowSound(t *testing.T) {
	st := newStream()
	r, buf := st.NewReader(), make([]byte, 8)
	expect := func(n int, err error) {
		t.Helper()
		if gotN, gotErr := r.Read(buf); gotN != n || gotErr != err {
			t.Fatalf("read %d bytes and error %v, want %d and %v", gotN, gotErr, n, err)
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
		t.Error("cancelled, it is not to be played")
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
			t.Fatal("the generation did not stop")
		}
		time.Sleep(time.Millisecond)
	}
	if got := len(st.Rendered()); got == 0 || got == len(st.pcm) {
		t.Errorf("%d of %d bytes ready", got, len(st.pcm))
	}
}
