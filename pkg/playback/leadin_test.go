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
		"lyrics at the start":      {sung(0), true},
		"short introduction":       {sung(2900), true},
		"long enough introduction": {sung(3000), false},
		"lyrics without syllables": {parser.FromSong(&songfile.Song{Timeline: []songfile.TimelineEvent{{Lyric: "la"}}}), true},
		"no lyrics":                {parser.FromSong(&songfile.Song{Timeline: []songfile.TimelineEvent{{DurationMS: 100, Syllables: []songfile.Syllable{{Pitch: "C4", DurationMS: 100}}}}}), false},
	} {
		if got := needsLeadIn(tc.song); got != tc.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	// Played slower, the same introduction may be enough.
	if needsLeadIn(Options{Speed: 50}.Arrange(sung(2000))) {
		t.Error("the 2s introduction lasts 4s at half speed")
	}
}

func leadInSong() *model.Karaoke {
	return parser.FromSong(&songfile.Song{Title: "Straight in", Timeline: []songfile.TimelineEvent{{DurationMS: 20000, Lyric: "la", Syllables: []songfile.Syllable{{Text: "la", DurationMS: 500, Pitch: "C4"}}}}})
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
			t.Errorf("countdown %d: %+v", want, got)
		}
		time.Sleep(countdownStep / 2)
	}
	time.Sleep(2 * countdownStep)
	if got := renderer.lastEvent(); got.Paused || got.Countdown != 0 || got.Position <= 0 || got.Position > 1000 {
		t.Errorf("the song should have started from the beginning: %+v", got)
	}
}

func TestStopAndPauseDuringLeadIn(t *testing.T) {
	fastCountdown(t)
	opts := Options{LeadIn: true}
	session := Start(leadInSong(), &fakeRenderer{}, synth.NewStream(nil), opts)
	session.Stop()
	if session.HasSinging() || session.eng.State() != model.STOPPED {
		t.Error("stopped during the countdown, nothing was sung")
	}

	renderer := &fakeRenderer{}
	session = Start(leadInSong(), renderer, synth.NewStream(nil), opts)
	defer session.Stop()
	session.TogglePause()
	time.Sleep(5 * countdownStep)
	if got := renderer.lastEvent(); !got.Paused || got.Countdown != 0 || got.Position != 0 {
		t.Errorf("Space should hold the countdown: %+v", got)
	}
	session.TogglePause()
	time.Sleep((resumeCountdown + 2) * countdownStep)
	if got := renderer.lastEvent(); got.Paused || got.Position <= 0 {
		t.Errorf("Space again should start the song: %+v", got)
	}
}
