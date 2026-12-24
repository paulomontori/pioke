// Package smf lê arquivos MIDI padrão (Standard MIDI File), o formato de .mid e .kar. Só entende o que
// está escrito no arquivo; o que é melodia, letra ou acompanhamento fica com quem traduz (ver
// parser.ParseKar).
package smf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// File é o arquivo como está escrito: tempos em ticks, sem nenhuma interpretação musical.
type File struct {
	Format   int // 0 ou 1
	Division Division
	Tracks   []Track
}

// Division diz quanto vale um tick: por semínima ou, se FramesPerSecond > 0, por quadro SMPTE.
type Division struct {
	TicksPerQuarter int
	FramesPerSecond float64
	TicksPerFrame   int
}

type Track struct{ Events []Event }

// Event é uma mensagem de canal ou um meta-evento, nunca os dois.
type Event struct {
	Tick    int64 // absoluto
	Status  byte  // 0x80, 0x90... 0xE0, sem o canal; 0xFF = meta-evento
	Channel int   // 0 a 15
	Data    [2]byte
	Meta    byte   // tipo do meta-evento
	Payload []byte // bytes crus: a codificação do texto é decidida na tradução
}

// Mensagens de canal e meta-eventos usados pelo PioKe.
const (
	NoteOff       = 0x80
	NoteOn        = 0x90
	Controller    = 0xB0
	ProgramChange = 0xC0
	PitchBend     = 0xE0
	MetaEvent     = 0xFF

	MetaText      = 0x01
	MetaTrackName = 0x03
	MetaLyric     = 0x05
	MetaEnd       = 0x2F
	MetaTempo     = 0x51
	MetaTimeSig   = 0x58
	MetaKeySig    = 0x59
)

var trackMark = []byte("MTrk")

var errTruncated = errors.New("arquivo MIDI incompleto")

// Parse lê um arquivo MIDI. Coleções antigas têm muitos arquivos com alguns bytes perdidos ou trocados,
// então aproveita tudo o que dá: de uma faixa danificada fica a parte anterior ao defeito, e a leitura
// continua na faixa seguinte. Só recusa um arquivo do qual não sobra nada.
func Parse(data []byte) (*File, error) { return parse(data, false) }

// ParseMeta é como Parse, mas só guarda os meta-eventos: textos, andamento, compasso e tom. É bem mais rápido,
// porque quase tudo num arquivo são notas.
func ParseMeta(data []byte) (*File, error) { return parse(data, true) }

func parse(data []byte, metaOnly bool) (*File, error) {
	data = unwrapRIFF(data)
	if len(data) < 14 || string(data[:4]) != "MThd" {
		return nil, errors.New("não é um arquivo MIDI")
	}
	size := int64(binary.BigEndian.Uint32(data[4:]))
	if size < 6 || size > int64(len(data)-8) {
		return nil, errors.New("cabeçalho MIDI inválido")
	}
	f := &File{Format: int(binary.BigEndian.Uint16(data[8:]))}
	switch f.Format {
	case 0, 1:
	case 2:
		return nil, errors.New("arquivo MIDI de formato 2 (sequências independentes) não é suportado")
	default:
		return nil, fmt.Errorf("formato MIDI desconhecido: %d", f.Format)
	}
	var err error
	if f.Division, err = parseDivision(binary.BigEndian.Uint16(data[12:])); err != nil {
		return nil, err
	}

	rest := data[8+size:]
	var damage error
	// Depois da última faixa pode haver sobras de outro arquivo, inclusive faixas inteiras: vale a contagem
	// do cabeçalho.
	declared := int(binary.BigEndian.Uint16(data[10:]))
	for tracks := 0; len(rest) >= 8 && (tracks < declared || declared == 0); {
		id, body := string(rest[:4]), rest[8:]
		size := int(min(int64(binary.BigEndian.Uint32(rest[4:])), int64(len(body))))
		if rest = body[size:]; !bytes.HasPrefix(rest, trackMark) {
			// O tamanho pode estar errado, ou há outra coisa no meio: a próxima faixa é onde estiver a
			// próxima marca.
			if next := bytes.Index(body, trackMark); next >= 0 {
				size, rest = min(size, next), body[next:]
			}
		}
		if id != string(trackMark) {
			continue
		}
		tracks++
		events, err := parseTrack(body[:size], metaOnly)
		if err != nil && damage == nil {
			damage = fmt.Errorf("faixa %d: %w", tracks, err)
		}
		if len(events) > 0 || err == nil {
			f.Tracks = append(f.Tracks, Track{Events: events})
		}
	}
	if len(f.Tracks) == 0 && damage != nil {
		return nil, damage
	}
	if len(f.Tracks) == 0 {
		return nil, errors.New("arquivo MIDI sem nenhuma faixa")
	}
	return f, nil
}

// unwrapRIFF tira o invólucro de arquivos .rmi, às vezes renomeados para .mid.
func unwrapRIFF(data []byte) []byte {
	if len(data) >= 20 && string(data[:4]) == "RIFF" && string(data[8:12]) == "RMID" {
		if i := bytes.Index(data, []byte("MThd")); i >= 0 {
			return data[i:]
		}
	}
	return data
}

func parseDivision(v uint16) (Division, error) {
	if v&0x8000 == 0 {
		if v == 0 {
			return Division{}, errors.New("divisão de tempo MIDI inválida")
		}
		return Division{TicksPerQuarter: int(v)}, nil
	}
	frames, ticks := -int(int8(v>>8)), int(v&0xFF)
	if ticks == 0 || frames != 24 && frames != 25 && frames != 29 && frames != 30 {
		return Division{}, errors.New("divisão de tempo SMPTE inválida")
	}
	fps := float64(frames)
	if frames == 29 {
		fps = 30000.0 / 1001
	}
	return Division{FramesPerSecond: fps, TicksPerFrame: ticks}, nil
}

// parseTrack retorna, junto com um erro, os eventos lidos antes dele.
func parseTrack(data []byte, metaOnly bool) ([]Event, error) {
	var events []Event
	if !metaOnly {
		events = make([]Event, 0, len(data)/4) // uma nota ocupa uns 3 ou 4 bytes
	}
	r := reader{data: data}
	tick := int64(0)
	running := byte(0) // último status de canal, que as mensagens seguintes podem omitir
	for len(r.data) > 0 {
		delta, err := r.varLen()
		if err != nil {
			return events, err
		}
		tick += delta
		if len(r.data) == 0 {
			return events, errTruncated
		}
		status := r.data[0]
		if status < 0x80 {
			if running == 0 {
				return events, fmt.Errorf("byte 0x%02X fora de lugar", status)
			}
			status = running
		} else {
			r.data = r.data[1:]
		}

		switch {
		case status == 0xFF:
			kind, err := r.take(1)
			if err != nil {
				return events, err
			}
			payload, err := r.block()
			if err != nil {
				return events, err
			}
			events = append(events, Event{Tick: tick, Status: MetaEvent, Meta: kind[0], Payload: payload})
			if kind[0] == MetaEnd {
				return events, nil
			}
		case status == 0xF0 || status == 0xF7: // SysEx: instruções para um aparelho específico
			if _, err := r.block(); err != nil {
				return events, err
			}
		case status > 0xF0:
			return events, fmt.Errorf("mensagem 0x%02X não existe em arquivo", status)
		default:
			running = status
			ev := Event{Tick: tick, Status: status & 0xF0, Channel: int(status & 0x0F)}
			n := 2
			if ev.Status == ProgramChange || ev.Status == 0xD0 {
				n = 1
			}
			b, err := r.take(n)
			if err != nil {
				return events, err
			}
			for i, v := range b {
				if v > 0x7F {
					return events, fmt.Errorf("byte de dados inválido: 0x%02X", v)
				}
				ev.Data[i] = v
			}
			if !metaOnly {
				events = append(events, ev)
			}
		}
	}
	return events, nil
}

type reader struct{ data []byte }

func (r *reader) take(n int) ([]byte, error) {
	if n > len(r.data) {
		return nil, errTruncated
	}
	b := r.data[:n]
	r.data = r.data[n:]
	return b, nil
}

// varLen lê um número de tamanho variável: 7 bits por byte, até 4 bytes.
func (r *reader) varLen() (int64, error) {
	var v int64
	for range 4 {
		b, err := r.take(1)
		if err != nil {
			return 0, err
		}
		v = v<<7 | int64(b[0]&0x7F)
		if b[0] < 0x80 {
			return v, nil
		}
	}
	return 0, errors.New("número de tamanho variável inválido")
}

// block lê um bloco precedido do próprio tamanho.
func (r *reader) block() ([]byte, error) {
	n, err := r.varLen()
	if err != nil {
		return nil, err
	}
	return r.take(int(n))
}
