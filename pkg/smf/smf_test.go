package smf_test

import (
	"reflect"
	"strings"
	"testing"

	"pioke/pkg/smf"
	"pioke/pkg/smf/smftest"
)

const header = "MThd\x00\x00\x00\x06\x00\x00\x00\x01\x01\xE0"

// track monta um arquivo de formato 0 com o corpo da faixa informado.
func track(body string) []byte {
	return []byte(header + "MTrk\x00\x00\x00" + string(rune(len(body))) + body)
}

func TestParseRoundTrip(t *testing.T) {
	want := &smf.File{Format: 1, Division: smf.Division{TicksPerQuarter: 480}, Tracks: []smf.Track{
		{Events: []smf.Event{smftest.Tempo(0, 90), smftest.Meta(200000, smf.MetaText, "/olá")}},
		{Events: append(smftest.Note(10, 300, 3, 60), smftest.Channel(400, smf.ProgramChange, 3, 24))},
	}}
	got, err := smf.Parse(smftest.Encode(want))
	if err != nil {
		t.Fatal(err)
	}
	for i := range got.Tracks { // o fim de faixa é acrescentado ao escrever
		events := got.Tracks[i].Events
		if last := events[len(events)-1]; last.Meta != smf.MetaEnd {
			t.Errorf("faixa %d termina com %+v", i, last)
		}
		got.Tracks[i].Events = events[:len(events)-1]
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lido:\n%+v\nescrito:\n%+v", got, want)
	}
}

func TestRunningStatusAndSysEx(t *testing.T) {
	f, err := smf.Parse(track("\x00\x91\x3C\x40" + "\x60\x3C\x00" + "\x00\xF0\x02\x01\xF7" + "\x00\xFF\x01\x01a" + "\x81\x00\x3E\x40"))
	if err != nil {
		t.Fatal(err)
	}
	want := []smf.Event{
		smftest.Channel(0, smf.NoteOn, 1, 60, 64), smftest.Channel(96, smf.NoteOn, 1, 60, 0),
		smftest.Meta(96, smf.MetaText, "a"), smftest.Channel(224, smf.NoteOn, 1, 62, 64),
	}
	if !reflect.DeepEqual(f.Tracks[0].Events, want) {
		t.Errorf("%+v", f.Tracks[0].Events)
	}
}

func TestToleratesCommonDefects(t *testing.T) {
	note := "\x00\x90\x3C\x40"
	for name, data := range map[string]string{
		"faixa maior que o arquivo": header + "MTrk\x00\x00\x10\x00" + note,
		"bloco desconhecido":        header + "XFIH\x00\x00\x00\x02ab" + string(track(note)[len(header):]),
		"invólucro RIFF":            "RIFF\x00\x00\x00\x00RMIDdata\x00\x00\x00\x00" + string(track(note)),
		"lixo depois do fim":        string(track(note+"\x00\xFF\x2F\x00\x99\x99")) + "abc",
	} {
		f, err := smf.Parse([]byte(data))
		if err != nil || len(f.Tracks) != 1 || f.Tracks[0].Events[0].Status != smf.NoteOn {
			t.Errorf("%s: %+v, %v", name, f, err)
		}
	}
}

// Um defeito numa faixa não pode custar as outras.
func TestRecoversDamagedFiles(t *testing.T) {
	const good = "\x00\x90\x3C\x40" + "\x60\x3C\x00"
	chunk := func(size int, body string) string {
		return "MTrk\x00\x00" + string([]byte{byte(size >> 8), byte(size)}) + body
	}
	for name, tc := range map[string]struct {
		data   string
		events []int // por faixa
		lost   int   // faixas do cabeçalho que não se salvam
	}{
		"byte trocado":            {chunk(12, good+"\x00\x3E\xFF\x00\x00") + chunk(7, good), []int{2, 2}, 0},
		"bytes perdidos":          {chunk(40, good) + chunk(7, good) + chunk(7, good), []int{2, 2, 2}, 0},
		"tamanho absurdo":         {chunk(0xFFFF, good) + chunk(7, good), []int{2, 2}, 0},
		"lixo entre as faixas":    {chunk(7, good) + "\x00\x00\x00" + chunk(7, good), []int{2, 2}, 0},
		"faixa inteira ilegível":  {chunk(3, "\x00\x3C\x40") + chunk(7, good), []int{2}, 1},
		"sobras de outro arquivo": {chunk(7, good) + "\x00\x00", []int{2}, 0},
	} {
		if name == "sobras de outro arquivo" {
			tc.data += chunk(7, good)
		}
		f, err := smf.Parse([]byte(header[:11] + string(rune(len(tc.events)+tc.lost)) + header[12:] + tc.data))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var events []int
		for _, tr := range f.Tracks {
			events = append(events, len(tr.Events))
		}
		if !reflect.DeepEqual(events, tc.events) {
			t.Errorf("%s: %v eventos por faixa, esperado %v", name, events, tc.events)
		}
	}
}

func TestRejectsInvalidFiles(t *testing.T) {
	for name, data := range map[string]string{
		"vazio":             "",
		"outro formato":     "isto não é um arquivo MIDI",
		"sem faixas":        header,
		"formato 2":         strings.Replace(header, "\x06\x00\x00", "\x06\x00\x02", 1) + "MTrk\x00\x00\x00\x00",
		"divisão zero":      header[:12] + "\x00\x00MTrk\x00\x00\x00\x00",
		"nota cortada":      string(track("\x00\x90\x3C")),
		"sem status":        string(track("\x00\x3C\x40")),
		"texto maior":       string(track("\x00\xFF\x01\x20abc")),
		"tempo sem fim":     string(track("\xFF\xFF\xFF\xFF\xFF")),
		"mensagem de porta": string(track("\x00\xF8")),
		"dado inválido":     string(track("\x00\x90\x3C\xC8")),
	} {
		if f, err := smf.Parse([]byte(data)); err == nil {
			t.Errorf("%s: aceito como %+v", name, f)
		}
	}
}

func TestSMPTEDivision(t *testing.T) {
	f, err := smf.Parse([]byte(header[:12] + "\xE7\x28MTrk\x00\x00\x00\x00"))
	if err != nil || f.Division != (smf.Division{FramesPerSecond: 25, TicksPerFrame: 40}) {
		t.Errorf("%+v, %v", f, err)
	}
}

func FuzzParse(f *testing.F) {
	f.Add(track("\x00\x91\x3C\x40\x60\x3C\x00\x00\xFF\x01\x01a"))
	f.Add(smftest.Encode(&smf.File{Format: 1, Division: smf.Division{TicksPerQuarter: 96}, Tracks: []smf.Track{{Events: smftest.Note(0, 9, 1, 60)}}}))
	f.Fuzz(func(t *testing.T, data []byte) {
		file, err := smf.Parse(data)
		if (file == nil) == (err == nil) {
			t.Fatal("precisa retornar o arquivo ou um erro")
		}
		if err != nil {
			return
		}
		for _, tr := range file.Tracks {
			last := int64(0)
			for _, e := range tr.Events {
				if e.Tick < last {
					t.Fatal("eventos fora de ordem")
				}
				last = e.Tick
			}
		}
	})
}
