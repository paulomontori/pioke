package song

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pioke/pkg/model"
	"pioke/pkg/scoring"
	"pioke/pkg/synth"
)

// loadScore builds a score with the given measures (1 beat = 1 second) and loads it.
func loadScore(t *testing.T, measures ...string) *model.Karaoke {
	t.Helper()
	xml := `<score-partwise><work><work-title>T</work-title></work>
<part-list><score-part id="P1"><part-name>Voice</part-name></score-part></part-list><part id="P1">
<measure><attributes><divisions>1</divisions></attributes><direction><sound tempo="60"/></direction>` +
		strings.Join(measures, "</measure><measure>") + `</measure></part></score-partwise>`
	path := filepath.Join(t.TempDir(), "t.musicxml")
	if err := os.WriteFile(path, []byte(xml), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSong(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func note(step, octave, duration, voice, extra string) string {
	return `<note><pitch><step>` + step + `</step><octave>` + octave + `</octave></pitch><duration>` + duration +
		`</duration><voice>` + voice + `</voice>` + extra + `</note>`
}

func TestTieAcrossBarlineIsOneNote(t *testing.T) {
	const start, stop = `<tie type="start"/>`, `<tie type="stop"/>`
	s := loadScore(t,
		note("C", "4", "4", "1", start+`<lyric><text>la</text></lyric>`),
		note("C", "4", "4", "1", stop+start),
		note("C", "4", "2", "1", stop)+note("C", "4", "2", "1", ""),
	)

	notes := scoring.ExtractReferenceNotes(s)
	if len(notes) != 2 || notes[0].DurationMS != 10000 || notes[1].StartMS != 10000 {
		t.Errorf("reference notes = %+v, want one of 10s and another of 2s", notes)
	}
	segs := synth.BuildSegments(s)
	if len(segs) != 2 || segs[0].DurationMS != 10000 || segs[1].DurationMS != 2000 {
		t.Errorf("segments = %+v, want 10s and 2s", segs)
	}
}

// Three simultaneous voices must not make the song longer: before, the third one played after the
// second.
func TestSimultaneousVoicesPlayTogether(t *testing.T) {
	const back = `<backup><duration>4</duration></backup>`
	const start, stop = `<tie type="start"/>`, `<tie type="stop"/>`
	s := loadScore(t,
		note("C", "5", "4", "1", "")+back+note("C", "3", "4", "2", "")+back+note("G", "3", "4", "3", start),
		note("D", "5", "4", "1", "")+back+note("D", "3", "4", "2", "")+back+note("G", "3", "4", "3", stop),
	)
	for _, timbre := range synth.Timbres {
		pcm := synth.RenderSongWithTimbre(s, timbre)
		seconds := float64(len(pcm)) / float64(synth.SampleRate*synth.ChannelCount*synth.BytesPerSample)
		if seconds < 8 || seconds > 8.6 { // the real timbre still rings a little at the end
			t.Errorf("%s: audio of %.2fs, want 8s", timbre, seconds)
		}
	}
}
