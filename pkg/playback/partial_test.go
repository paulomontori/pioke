package playback

import (
	"encoding/binary"
	"math"
	"testing"

	"pioke/pkg/model"
	"pioke/pkg/scoring"
	"pioke/pkg/synth"
)

// Quem canta bem e para no meio não pode perder pontos pelo que não chegou a tocar.
func TestPartialScoreIgnoresTheRest(t *testing.T) {
	s := &model.Song{}
	for i := range 8 {
		s.Timeline = append(s.Timeline, model.TimelineEvent{TimeMS: int64(i) * 1000, DurationMS: 1000, Syllables: []model.Syllable{
			{Text: "la ", DurationMS: 900, Pitch: []string{"A4", "C5"}[i%2]},
		}})
	}
	const stop = 3400 // no meio da quarta nota
	pcm := make([]byte, 2*synth.SampleRate*stop/1000)
	for i := range len(pcm) / 2 {
		ms := i * 1000 / synth.SampleRate
		freq, _ := synth.NoteNameToFrequency(s.Timeline[ms/1000].Syllables[0].Pitch)
		if ms%1000 < 900 {
			v := 9000 * math.Sin(2*math.Pi*freq*float64(i)/synth.SampleRate)
			binary.LittleEndian.PutUint16(pcm[2*i:], uint16(int16(v)))
		}
	}

	r := Recording{Song: s, PCM: pcm, StoppedAtMS: stop}
	partial := r.Score(scoring.PresetMedium)
	if len(partial.Notes) != 3 || partial.FinalScore < 90 || partial.CoverageScore != 100 {
		t.Errorf("nota parcial = %.0f com %d notas, cobertura %.0f", partial.FinalScore, len(partial.Notes), partial.CoverageScore)
	}
	r.StoppedAtMS = 0
	if whole := r.Score(scoring.PresetMedium); len(whole.Notes) != 8 || whole.FinalScore > partial.FinalScore-30 {
		t.Errorf("como música inteira = %.0f com %d notas", whole.FinalScore, len(whole.Notes))
	}
	if len(s.Timeline[7].Syllables) != 1 {
		t.Error("a música original foi alterada")
	}
}

func TestSongsWithoutLyricsAreNotScored(t *testing.T) {
	s := &model.Song{Title: "Instrumental", Timeline: []model.TimelineEvent{{DurationMS: 200, Lyric: "[SOLO]", Syllables: []model.Syllable{{DurationMS: 200, Pitch: "C4"}}}}}
	session := Start(s, &fakeRenderer{}, nil, Options{Record: true})
	if session.HasMic() || session.opts.Record {
		t.Error("sem letra, o microfone não deveria ser ligado")
	}
	<-session.Done()
	session.Stop()
	if session.HasSinging() || session.Recording() != nil {
		t.Error("uma música sem letra não vale nota")
	}
}
