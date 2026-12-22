package audio

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func sine(ms int) []byte {
	var pcm []byte
	for i := range 44100 * ms / 1000 {
		v := uint16(int16(20000 * math.Sin(2*math.Pi*440*float64(i)/44100)))
		pcm = binary.LittleEndian.AppendUint16(pcm, v)
		pcm = binary.LittleEndian.AppendUint16(pcm, v)
	}
	return pcm
}

func TestExportPath(t *testing.T) {
	for in, want := range map[string]string{"a.mp3": "a.mp3", "A.WAV": "A.WAV", "pasta/musica": "pasta/musica.mp3", "a.ogg": "", "a.txt": ""} {
		if got, err := ExportPath(in); got != want || (err != nil) != (want == "") {
			t.Errorf("ExportPath(%q) = %q, %v", in, got, err)
		}
	}
}

func TestExportMP3(t *testing.T) {
	path := filepath.Join(t.TempDir(), "musica.mp3")
	pcm := sine(2000)
	if err := Export(path, pcm, 44100, "Canção", "Zé"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("ID3")) || !bytes.Contains(data, []byte("C\x00a\x00n\x00\xe7\x00\xe3\x00o\x00")) {
		t.Errorf("etiqueta sem o título: % x", data[:40])
	}
	tag := 10 + int(data[6])<<21 + int(data[7])<<14 + int(data[8])<<7 + int(data[9])

	// Percorre os quadros até o fim: cada um começa com o cabeçalho de 256 kbps, 44,1 kHz, estéreo.
	frames, pos := 0, tag
	for ; pos < len(data); frames++ {
		h := data[pos:]
		if len(h) < 4 || h[0] != 0xFF || h[1] != 0xFB || h[2]&0xFC != 0xD0 || h[3]>>6 != 0 {
			t.Fatalf("quadro %d inválido: % x", frames, h[:min(4, len(h))])
		}
		pos += 144*256000/44100 + int(h[2]>>1&1)
	}
	if pos != len(data) {
		t.Errorf("o último quadro termina em %d, mas o arquivo tem %d bytes", pos, len(data))
	}
	if got := float64(frames) * 1152 / 44100; got < 2 || got > 2.1 {
		t.Errorf("MP3 com %.2fs, esperado pouco mais de 2s", got)
	}
}

func TestExportWAV(t *testing.T) {
	path := filepath.Join(t.TempDir(), "musica.wav")
	pcm := sine(100)
	if err := Export(path, pcm, 44100, "", ""); err != nil {
		t.Fatal(err)
	}
	if got, rate, channels, err := ReadWAV(path); err != nil || !bytes.Equal(got, pcm) || rate != 44100 || channels != 2 {
		t.Errorf("WAV diferente do original: %d bytes, %d Hz, %d canais, %v", len(got), rate, channels, err)
	}
}
