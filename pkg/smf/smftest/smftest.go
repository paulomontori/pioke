// Package smftest escreve arquivos MIDI para os testes, para o repositório não precisar guardar arquivos
// de terceiros.
package smftest

import (
	"cmp"
	"encoding/binary"
	"slices"

	"pioke/pkg/smf"
)

// Encode escreve f. As faixas não precisam estar em ordem de tempo nem ter o fim marcado.
func Encode(f *smf.File) []byte {
	out := []byte("MThd\x00\x00\x00\x06")
	out = binary.BigEndian.AppendUint16(out, uint16(f.Format))
	out = binary.BigEndian.AppendUint16(out, uint16(len(f.Tracks)))
	out = binary.BigEndian.AppendUint16(out, uint16(f.Division.TicksPerQuarter))
	for _, t := range f.Tracks {
		body := encodeTrack(t)
		out = append(out, "MTrk"...)
		out = binary.BigEndian.AppendUint32(out, uint32(len(body)))
		out = append(out, body...)
	}
	return out
}

func encodeTrack(t smf.Track) []byte {
	events := slices.Clone(t.Events)
	slices.SortStableFunc(events, func(a, b smf.Event) int { return cmp.Compare(a.Tick, b.Tick) })
	var out []byte
	var at int64
	for _, e := range events {
		out = appendVarLen(out, e.Tick-at)
		at = e.Tick
		if e.Status == smf.MetaEvent {
			out = append(out, 0xFF, e.Meta)
			out = appendVarLen(out, int64(len(e.Payload)))
			out = append(out, e.Payload...)
			continue
		}
		out = append(out, e.Status|byte(e.Channel), e.Data[0])
		if e.Status != smf.ProgramChange {
			out = append(out, e.Data[1])
		}
	}
	return append(out, 0, 0xFF, smf.MetaEnd, 0)
}

func appendVarLen(out []byte, v int64) []byte {
	b := []byte{byte(v & 0x7F)}
	for v >>= 7; v > 0; v >>= 7 {
		b = append([]byte{byte(v&0x7F) | 0x80}, b...)
	}
	return append(out, b...)
}

// Meta é um meta-evento com texto ou bytes.
func Meta(tick int64, kind byte, payload string) smf.Event {
	return smf.Event{Tick: tick, Status: smf.MetaEvent, Meta: kind, Payload: []byte(payload)}
}

// Tempo muda o andamento.
func Tempo(tick int64, bpm float64) smf.Event {
	us := uint32(60e6 / bpm)
	return Meta(tick, smf.MetaTempo, string([]byte{byte(us >> 16), byte(us >> 8), byte(us)}))
}

// Channel é uma mensagem de canal.
func Channel(tick int64, status byte, channel int, data ...byte) smf.Event {
	e := smf.Event{Tick: tick, Status: status, Channel: channel}
	copy(e.Data[:], data)
	return e
}

// Note toca uma nota com intensidade 90.
func Note(tick, duration int64, channel, key int) []smf.Event {
	return []smf.Event{Channel(tick, smf.NoteOn, channel, byte(key), 90), Channel(tick+duration, smf.NoteOff, channel, byte(key), 0)}
}
