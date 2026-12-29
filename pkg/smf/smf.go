// Package smf reads Standard MIDI Files, the format of .mid and .kar. It only understands what is
// written in the file; what is melody, lyrics or accompaniment is up to the translator (see
// parser.ParseKar).
package smf

import (
	"bytes"
	"encoding/binary"

	"pioke/pkg/i18n"
)

// File is the file as written: times in ticks, with no musical interpretation.
type File struct {
	Format   int // 0 or 1
	Division Division
	Tracks   []Track
}

// Division says how much a tick is worth: per quarter note or, if FramesPerSecond > 0, per SMPTE
// frame.
type Division struct {
	TicksPerQuarter int
	FramesPerSecond float64
	TicksPerFrame   int
}

type Track struct{ Events []Event }

// Event is a channel message or a meta event, never both.
type Event struct {
	Tick    int64 // absolute
	Status  byte  // 0x80, 0x90... 0xE0, without the channel; 0xFF = meta event
	Channel int   // 0 to 15
	Data    [2]byte
	Meta    byte   // type of the meta event
	Payload []byte // raw bytes: the text encoding is decided in the translation
}

// Channel messages and meta events used by PioKe.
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

var errTruncated = i18n.Error("incomplete MIDI file")

// Parse reads a MIDI file. Old collections have many files with a few bytes lost or swapped, so it
// uses everything it can: the part of a damaged track before the defect is kept, and the reading
// goes on in the next track. It only rejects a file from which nothing is left.
func Parse(data []byte) (*File, error) { return parse(data, false) }

// ParseMeta is like Parse, but only keeps the meta events: texts, tempo, time signature and key. It
// is much faster, because almost everything in a file is notes.
func ParseMeta(data []byte) (*File, error) { return parse(data, true) }

func parse(data []byte, metaOnly bool) (*File, error) {
	data = unwrapRIFF(data)
	if len(data) < 14 || string(data[:4]) != "MThd" {
		return nil, i18n.Error("not a MIDI file")
	}
	size := int64(binary.BigEndian.Uint32(data[4:]))
	if size < 6 || size > int64(len(data)-8) {
		return nil, i18n.Error("invalid MIDI header")
	}
	f := &File{Format: int(binary.BigEndian.Uint16(data[8:]))}
	switch f.Format {
	case 0, 1:
	case 2:
		return nil, i18n.Error("MIDI files of format 2 (independent sequences) are not supported")
	default:
		return nil, i18n.Errorf("unknown MIDI format: %d", f.Format)
	}
	var err error
	if f.Division, err = parseDivision(binary.BigEndian.Uint16(data[12:])); err != nil {
		return nil, err
	}

	rest := data[8+size:]
	var damage error
	// After the last track there may be leftovers from another file, even whole tracks: the count
	// in the header is what matters.
	declared := int(binary.BigEndian.Uint16(data[10:]))
	for tracks := 0; len(rest) >= 8 && (tracks < declared || declared == 0); {
		id, body := string(rest[:4]), rest[8:]
		size := int(min(int64(binary.BigEndian.Uint32(rest[4:])), int64(len(body))))
		if rest = body[size:]; !bytes.HasPrefix(rest, trackMark) {
			// The size may be wrong, or there is something else in between: the next track is
			// wherever the next mark is.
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
			damage = i18n.Errorf("track %d: %w", tracks, err)
		}
		if len(events) > 0 || err == nil {
			f.Tracks = append(f.Tracks, Track{Events: events})
		}
	}
	if len(f.Tracks) == 0 && damage != nil {
		return nil, damage
	}
	if len(f.Tracks) == 0 {
		return nil, i18n.Error("MIDI file without any tracks")
	}
	return f, nil
}

// unwrapRIFF removes the wrapper of .rmi files, sometimes renamed to .mid.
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
			return Division{}, i18n.Error("invalid MIDI time division")
		}
		return Division{TicksPerQuarter: int(v)}, nil
	}
	frames, ticks := -int(int8(v>>8)), int(v&0xFF)
	if ticks == 0 || frames != 24 && frames != 25 && frames != 29 && frames != 30 {
		return Division{}, i18n.Error("invalid SMPTE time division")
	}
	fps := float64(frames)
	if frames == 29 {
		fps = 30000.0 / 1001
	}
	return Division{FramesPerSecond: fps, TicksPerFrame: ticks}, nil
}

// parseTrack returns, along with an error, the events read before it.
func parseTrack(data []byte, metaOnly bool) ([]Event, error) {
	var events []Event
	if !metaOnly {
		events = make([]Event, 0, len(data)/4) // a note takes about 3 or 4 bytes
	}
	r := reader{data: data}
	tick := int64(0)
	running := byte(0) // last channel status, which the following messages may omit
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
				return events, i18n.Errorf("byte 0x%02X out of place", status)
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
		case status == 0xF0 || status == 0xF7: // SysEx: instructions for a specific device
			if _, err := r.block(); err != nil {
				return events, err
			}
		case status > 0xF0:
			return events, i18n.Errorf("message 0x%02X does not exist in a file", status)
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
					return events, i18n.Errorf("invalid data byte: 0x%02X", v)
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

// varLen reads a variable-length number: 7 bits per byte, up to 4 bytes.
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
	return 0, i18n.Error("invalid variable-length number")
}

// block reads a block preceded by its own size.
func (r *reader) block() ([]byte, error) {
	n, err := r.varLen()
	if err != nil {
		return nil, err
	}
	return r.take(int(n))
}
