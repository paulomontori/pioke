package audio

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"github.com/braheezy/shine-mp3/pkg/mp3"

	"pioke/pkg/i18n"
)

// ExportPath checks whether it is possible to export to path, whose format comes from the
// extension: .mp3 or .wav. Without an extension, it adds .mp3.
func ExportPath(path string) (string, error) {
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".mp3", ".wav":
		return path, nil
	case "":
		return path + ".mp3", nil
	default:
		return "", i18n.Errorf("can't export to %s: use .mp3 or .wav", ext)
	}
}

// Export saves 16-bit stereo PCM audio in the format given by the extension of path (see
// ExportPath). title and artist identify the song in music players; only the MP3 keeps them.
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
		return i18n.Errorf("failed to save the MP3: %w", err)
	}
	return nil
}

const (
	mp3Bitrate      = 256 // kbps
	mp3BitrateIndex = 13  // position of mp3Bitrate in the MPEG-1 Layer III table
	mp3FrameSamples = 1152
	// mp3Gain makes up for the encoder, which raises the volume by 1 dB and could distort the
	// peaks.
	mp3Gain = 0.89
)

// encodeMP3 converts 16-bit stereo PCM audio to MP3.
func encodeMP3(pcm []byte, sampleRate int) ([]byte, error) {
	if sampleRate != 44100 && sampleRate != 48000 {
		return nil, i18n.Errorf("sample rate not supported in MP3: %d Hz", sampleRate)
	}
	if len(pcm) == 0 {
		return nil, i18n.Error("there is no audio to export")
	}

	// The encoder delays the sound by about one frame, so an extra frame of silence goes in to keep
	// the end of the song from being cut.
	const frame = 2 * mp3FrameSamples
	n := len(pcm) / 2
	samples := make([]int16, (n+frame-1)/frame*frame+frame)
	for i := range n {
		v := int16(binary.LittleEndian.Uint16(pcm[2*i:]))
		samples[i] = int16(math.Round(float64(v) * mp3Gain))
	}

	enc := mp3.NewEncoder(sampleRate, 2)
	// The constructor fixes 128 kbps; these are the fields it derives from the bit rate.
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
	// The encoder only delivers multiples of 4 bytes and holds back the rest of the last frame,
	// which is silence: fill it with zeros so that the file does not end cut short.
	out.Write(make([]byte, max(size-out.Len(), 0)))
	return out.Bytes(), nil
}

// id3Tag builds an ID3v2.3 tag with the title and the artist.
func id3Tag(title, artist string) []byte {
	var frames bytes.Buffer
	for _, f := range []struct{ id, text string }{{"TIT2", title}, {"TPE1", artist}} {
		if f.text == "" {
			continue
		}
		text := []byte{1, 0xFF, 0xFE} // UTF-16 with a byte order mark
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
	// The size of the tag uses only 7 bits of each byte.
	n := frames.Len()
	header := []byte{'I', 'D', '3', 3, 0, 0, byte(n >> 21 & 0x7F), byte(n >> 14 & 0x7F), byte(n >> 7 & 0x7F), byte(n & 0x7F)}
	return append(header, frames.Bytes()...)
}
