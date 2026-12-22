package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"github.com/braheezy/shine-mp3/pkg/mp3"
)

// ExportPath confere se dá para exportar para path, cujo formato vem da extensão: .mp3 ou .wav. Sem
// extensão, acrescenta .mp3.
func ExportPath(path string) (string, error) {
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".mp3", ".wav":
		return path, nil
	case "":
		return path + ".mp3", nil
	default:
		return "", fmt.Errorf("não sei exportar para %s: use .mp3 ou .wav", ext)
	}
}

// Export salva áudio PCM estéreo de 16 bits no formato indicado pela extensão de path (ver
// ExportPath). title e artist identificam a música nos tocadores; só o MP3 os guarda.
func Export(path string, pcm []byte, sampleRate int, title, artist string) error {
	path, err := ExportPath(path)
	if err != nil {
		return err
	}
	if strings.EqualFold(filepath.Ext(path), ".wav") {
		return WriteWAV(path, pcm, sampleRate, 2)
	}
	data, err := encodeMP3(pcm, sampleRate)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, append(id3Tag(title, artist), data...), 0o644); err != nil {
		return fmt.Errorf("falha ao salvar o MP3: %w", err)
	}
	return nil
}

const (
	mp3Bitrate      = 256 // kbps
	mp3BitrateIndex = 13  // posição de mp3Bitrate na tabela do MPEG-1 Layer III
	mp3FrameSamples = 1152
	// mp3Gain compensa o codificador, que aumenta o volume em 1 dB e poderia distorcer os picos.
	mp3Gain = 0.89
)

// encodeMP3 converte áudio PCM estéreo de 16 bits em MP3.
func encodeMP3(pcm []byte, sampleRate int) ([]byte, error) {
	if sampleRate != 44100 && sampleRate != 48000 {
		return nil, fmt.Errorf("taxa de amostragem não suportada no MP3: %d Hz", sampleRate)
	}
	if len(pcm) == 0 {
		return nil, errors.New("não há áudio para exportar")
	}

	// O codificador atrasa o som em cerca de um quadro, então vai um quadro de silêncio a mais para o
	// fim da música não ser cortado.
	const frame = 2 * mp3FrameSamples
	n := len(pcm) / 2
	samples := make([]int16, (n+frame-1)/frame*frame+frame)
	for i := range n {
		v := int16(binary.LittleEndian.Uint16(pcm[2*i:]))
		samples[i] = int16(math.Round(float64(v) * mp3Gain))
	}

	enc := mp3.NewEncoder(sampleRate, 2)
	// O construtor fixa 128 kbps; estes são os campos que ele deriva da taxa de bits.
	slots := mp3FrameSamples * mp3Bitrate * 1000 / 8 / float64(sampleRate)
	enc.Mpeg.Bitrate = mp3Bitrate
	enc.Mpeg.BitrateIndex = mp3BitrateIndex
	enc.Mpeg.WholeSlotsPerFrame = int64(slots)
	enc.Mpeg.FracSlotsPerFrame = slots - math.Floor(slots)
	enc.Mpeg.SlotLag = -enc.Mpeg.FracSlotsPerFrame

	var out bytes.Buffer
	size := 0
	for i := 0; i < len(samples); i += frame {
		data, written := enc.EncodeBufferInterleaved(samples[i : i+frame])
		out.Write(data[:written])
		size += int(enc.Mpeg.WholeSlotsPerFrame + enc.Mpeg.Padding)
	}
	// O codificador só entrega múltiplos de 4 bytes e retém o resto do último quadro, que é silêncio:
	// completa com zeros para o arquivo não terminar cortado.
	out.Write(make([]byte, max(size-out.Len(), 0)))
	return out.Bytes(), nil
}

// id3Tag monta uma etiqueta ID3v2.3 com o título e o artista.
func id3Tag(title, artist string) []byte {
	var frames bytes.Buffer
	for _, f := range []struct{ id, text string }{{"TIT2", title}, {"TPE1", artist}} {
		if f.text == "" {
			continue
		}
		text := []byte{1, 0xFF, 0xFE} // UTF-16 com marca de ordem
		for _, u := range utf16.Encode([]rune(f.text)) {
			text = binary.LittleEndian.AppendUint16(text, u)
		}
		frames.WriteString(f.id)
		frames.Write(binary.BigEndian.AppendUint32(nil, uint32(len(text))))
		frames.Write([]byte{0, 0})
		frames.Write(text)
	}
	if frames.Len() == 0 {
		return nil
	}
	// O tamanho da etiqueta usa só 7 bits de cada byte.
	n := frames.Len()
	header := []byte{'I', 'D', '3', 3, 0, 0, byte(n >> 21 & 0x7F), byte(n >> 14 & 0x7F), byte(n >> 7 & 0x7F), byte(n & 0x7F)}
	return append(header, frames.Bytes()...)
}
