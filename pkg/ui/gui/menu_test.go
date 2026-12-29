package gui

import (
	"image"
	"slices"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"pioke/pkg/i18n"
	"pioke/pkg/party"
	"pioke/pkg/playback"
	"pioke/pkg/profile"
	"pioke/pkg/scoring"
	"pioke/pkg/synth"
	"pioke/pkg/voice"
)

func rowOf(label string) int {
	return slices.IndexFunc(options, func(o option) bool { return o.label == label })
}

func TestMenuWithRemote(t *testing.T) {
	s := newTestSelectScreen(testItems())
	m := Menu{open: true}
	goTo := func(label string, keys ...navKey) {
		for range len(options) {
			if m.row != rowOf(label) {
				m.navigate(navDown, s.setOption)
			}
		}
		for _, k := range keys {
			m.navigate(k, s.setOption)
		}
	}
	goTo("Key", navRight)
	goTo("Speed", navLeft, navLeft)
	goTo("Voice effect", navConfirm, navRight, navRight)
	goTo("Voice volume", navLeft)
	goTo("Score my singing", navConfirm)
	goTo("Difficulty", navRight)
	goTo("On-screen melody", navRight)
	got := s.Settings()
	if got.Transpose != 1 || got.Speed != 80 || got.Effect != voice.Tuned || got.VoiceVolume != 80 || !got.Record || got.Preset != scoring.PresetHard || !got.Waves {
		t.Errorf("choices = %+v", got)
	}
	m.row = 0
	m.navigate(navUp, s.setOption)
	if m.row != len(options)-1 {
		t.Error("going up from the first row should lead to the last")
	}
	if m.navigate(navBack, s.setOption); m.open {
		t.Error("back should close the menu")
	}
}

func TestMenuWithMouse(t *testing.T) {
	s := newTestSelectScreen(testItems())
	m := Menu{open: true}
	row := rowOf("Speed")
	y := menuRowY(row) + menuRowH/2
	m.pointAt(menuX+50, y, 0, s.setOption)
	if m.row != row || s.Settings().Speed != 100 {
		t.Errorf("moving the mouse only picks the row: %d, %d%%", m.row, s.Settings().Speed)
	}
	m.pointAt(menuX+50, y, 1, s.setOption)
	if s.Settings().Speed != 110 {
		t.Errorf("click: %d%%", s.Settings().Speed)
	}
	m.pointAt(menuX+menuW-menuPadding-menuValueW+5, y, 1, s.setOption)
	m.pointAt(menuX+50, y, -1, s.setOption)
	if s.Settings().Speed != 90 {
		t.Errorf("the left arrow and the right button should go back: %d%%", s.Settings().Speed)
	}
	if m.pointAt(menuX-20, y, 1, s.setOption); m.open {
		t.Error("clicking outside should close it")
	}
}

func TestMenuFits(t *testing.T) {
	fonts := NewFonts()
	if bottom := menuRowY(len(options)-1) + menuRowH; bottom > menuY+menuH-46 {
		t.Errorf("the rows go down to %d, over the explanation", bottom)
	}
	defer i18n.Set(i18n.Current())
	for _, lang := range i18n.Langs {
		i18n.Set(lang)
		for _, opt := range options {
			s := Settings{Timbre: synth.TimbreReal, Speed: 100, VoiceVolume: 100, Preset: scoring.PresetEasy}
			if opt.active != nil && menuInactiveHint[opt.label] == "" {
				t.Errorf("%s: does not say why it makes no difference", opt.label)
			}
			if w := text.Advance(i18n.T(opt.label), fonts.Header); w > menuW-2*menuPadding-menuValueW {
				t.Errorf("%s: %q does not fit", opt.label, i18n.T(opt.label))
			}
			if w := text.Advance(i18n.T(menuInactiveHint[opt.label]), fonts.Header); w > menuW-2*menuPadding {
				t.Errorf("%s: the reason %q does not fit", opt.label, i18n.T(menuInactiveHint[opt.label]))
			}
			for range 15 { // goes through every value
				if w := text.Advance(opt.value(s), fonts.Header); w > menuValueW-2*menuArrowW {
					t.Fatalf("%s: %q does not fit", opt.label, opt.value(s))
				}
				if w := text.Advance(opt.hint(s), fonts.Header); w > menuW-2*menuPadding {
					t.Fatalf("%s: the explanation %q does not fit", opt.label, opt.hint(s))
				}
				opt.change(&s, 1)
			}
		}
	}
}

func TestVoiceOutputCycles(t *testing.T) {
	s := Settings{Outputs: []string{"TV", "Speakers"}}
	change := options[rowOf("Voice output")].change
	for _, want := range []string{"TV", "Speakers", ""} {
		if change(&s, 1); s.VoiceOutput != want {
			t.Errorf("output %q, want %q", s.VoiceOutput, want)
		}
	}
	s.VoiceOutput = "unplugged"
	if change(&s, 1); s.VoiceOutput != "TV" {
		t.Errorf("from an output that is gone: %q", s.VoiceOutput)
	}
}

func TestOnlySoundChangesRestart(t *testing.T) {
	base := Settings{Timbre: synth.TimbreReal, Speed: 100, Preset: scoring.PresetEasy}
	for label, want := range map[string]bool{
		"Key": true, "Speed": true, "Timbre": true, "Guide melody": true, "Score my singing": true,
		"Voice effect": false, "Voice volume": false, "Difficulty": false, "On-screen melody": false, "Audience videos": false, "Language (Idioma)": false,
	} {
		s := base
		options[rowOf(label)].change(&s, 1)
		if s.needsRestart(base) != want {
			t.Errorf("%s: restart = %v", label, !want)
		}
	}
}

func TestVideoWall(t *testing.T) {
	left := 2
	next := func() (party.Video, bool) {
		if left == 0 {
			return party.Video{}, false
		}
		left--
		return party.Video{Frames: make([]image.Image, 12), FPS: 12}, true
	}
	var v videoWall
	ticks := 0
	for v.update(next); v.video != nil && ticks < 1000; ticks++ {
		v.update(next)
	}
	if left != 0 || ticks != 2*videoPlays*60 {
		t.Errorf("two 1 s videos stayed for %d frames", ticks)
	}
}

func TestPhoneSingerGetsOriginalTone(t *testing.T) {
	a := NewApp(t.TempDir(), playback.Options{}, scoring.PresetEasy, nil)
	a.profile = &profile.Profile{}
	a.sel = NewSelectScreen(testItems(), Settings{Transpose: 3, Speed: 90})
	a.crowd = newCrowd(a.sel.fonts, testItems())
	a.play(party.Request{Song: testItems()[0], Singer: "Ana"})
	if s := a.sel.Settings(); s.Transpose != 0 || s.Speed != 100 {
		t.Errorf("Ana started with key %+d and speed %d%%", s.Transpose, s.Speed)
	}
	a.sel.settings.Transpose = -2 // changed from the phone
	a.backHome()
	if s := a.sel.Settings(); s.Transpose != 3 || s.Speed != 90 {
		t.Errorf("the screen's choices should come back: %+d, %d%%", s.Transpose, s.Speed)
	}
}

func TestVoiceReturnStartsOff(t *testing.T) {
	s := NewSelectScreen(nil, Settings{}).Settings()
	v := newVoiceReturn()
	if v.apply(s, Settings{}); v.on || v.busy != nil {
		t.Error("without a saved choice, the microphone must not come out of the speakers")
	}
}

func TestLanguageChangesAtOnce(t *testing.T) {
	defer i18n.Set(i18n.Current())
	i18n.Set(i18n.English)
	s := newTestSelectScreen(testItems())
	row := rowOf("Language (Idioma)")
	if got := options[row].value(s.Settings()); got != "English" {
		t.Errorf("starts in %q", got)
	}
	s.setOption(row, 1)
	if i18n.Current() != i18n.Portuguese || s.Settings().Language != i18n.Portuguese || options[row].value(s.Settings()) != "Português" {
		t.Errorf("after the change: %q, %+v", i18n.Current(), s.Settings().Language)
	}
	s.setOption(row, 1)
	if i18n.Current() != i18n.English {
		t.Error("it should go back to English")
	}
}

func TestSavedLanguage(t *testing.T) {
	defer i18n.Set(i18n.Current())
	for _, c := range []struct {
		given map[string]bool
		want  i18n.Lang
	}{{nil, i18n.Portuguese}, {map[string]bool{"lang": true}, i18n.English}} {
		i18n.Set(i18n.English)
		a := NewApp(t.TempDir(), playback.Options{}, scoring.PresetEasy, c.given)
		a.profile = &profile.Profile{Preferences: &profile.Preferences{Language: "pt"}}
		a.usePreferences()
		if i18n.Current() != c.want {
			t.Errorf("given %v: %q, want %q", c.given, i18n.Current(), c.want)
		}
	}
}
