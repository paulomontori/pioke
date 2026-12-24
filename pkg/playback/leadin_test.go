package playback

import (
	"testing"
	"time"

	"pioke/pkg/model"
	"pioke/pkg/parser"
	"pioke/pkg/songfile"
	"pioke/pkg/synth"
)

func TestNeedsLeadIn(t *testing.T) {
	sung := func(ms int64) *model.Karaoke {
		return parser.FromSong(&songfile.Song{Timeline: []songfile.TimelineEvent{
			{DurationMS: ms, Lyric: "[INTRO]", ChordStr: "C"},
			{TimeMS: ms, DurationMS: 1000, Syllables: []songfile.Syllable{{Text: "la", DurationMS: 500, Pitch: "C4"}}},
		}})
	}
	for name, tc := range map[string]struct {
		song *model.Karaoke
		want bool
	}{
		"letra no começo":       {sung(0), true},
		"introdução curta":      {sung(2900), true},
		"introdução suficiente": {sung(3000), false},
		"letra sem sílabas":     {parser.FromSong(&songfile.Song{Timeline: []songfile.TimelineEvent{{Lyric: "la"}}}), true},
		"sem letra":             {parser.FromSong(&songfile.Song{Timeline: []songfile.TimelineEvent{{DurationMS: 100, Syllables: []songfile.Syllable{{Pitch: "C4", DurationMS: 100}}}}}), false},
	} {
		if got := needsLeadIn(tc.song); got != tc.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	// Tocada mais devagar, a mesma introdução pode bastar.
	if needsLeadIn(Options{Speed: 50}.Arrange(sung(2000))) {
		t.Error("a introdução de 2s dura 4s na metade da velocidade")
	}
}

func leadInSong() *model.Karaoke {
	return parser.FromSong(&songfile.Song{Title: "Direta", Timeline: []songfile.TimelineEvent{{DurationMS: 20000, Lyric: "la", Syllables: []songfile.Syllable{{Text: "la", DurationMS: 500, Pitch: "C4"}}}}})
}

func TestLeadInCountsBeforeTheSong(t *testing.T) {
	fastCountdown(t)
	s, renderer := leadInSong(), &fakeRenderer{}
	opts := Options{Timbre: synth.TimbreAdditive, LeadIn: true}
	session := Start(s, renderer, Stream(s, opts), opts)
	defer session.Stop()

	for want := resumeCountdown; want > 0; want-- {
		time.Sleep(countdownStep / 2)
		got := renderer.lastEvent()
		if got.Countdown != want || got.Position != 0 || got.Song == nil || got.Song != s {
			t.Errorf("contagem %d: %+v", want, got)
		}
		time.Sleep(countdownStep / 2)
	}
	time.Sleep(2 * countdownStep)
	if got := renderer.lastEvent(); got.Paused || got.Countdown != 0 || got.Position <= 0 || got.Position > 1000 {
		t.Errorf("a música deveria ter começado do início: %+v", got)
	}
}

func TestStopAndPauseDuringLeadIn(t *testing.T) {
	fastCountdown(t)
	opts := Options{LeadIn: true}
	session := Start(leadInSong(), &fakeRenderer{}, synth.NewStream(nil), opts)
	session.Stop()
	if session.HasSinging() || session.eng.State() != model.STOPPED {
		t.Error("parada na contagem, nada foi cantado")
	}

	renderer := &fakeRenderer{}
	session = Start(leadInSong(), renderer, synth.NewStream(nil), opts)
	defer session.Stop()
	session.TogglePause()
	time.Sleep(5 * countdownStep)
	if got := renderer.lastEvent(); !got.Paused || got.Countdown != 0 || got.Position != 0 {
		t.Errorf("Espaço deveria segurar a contagem: %+v", got)
	}
	session.TogglePause()
	time.Sleep((resumeCountdown + 2) * countdownStep)
	if got := renderer.lastEvent(); got.Paused || got.Position <= 0 {
		t.Errorf("Espaço de novo deveria começar a música: %+v", got)
	}
}
