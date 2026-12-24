package gui

import (
	"image"
	"slices"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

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
	goTo("Tom", navRight)
	goTo("Velocidade", navLeft, navLeft)
	goTo("Efeito na voz", navConfirm, navRight, navRight)
	goTo("Volume da voz", navLeft)
	goTo("Dar nota", navConfirm)
	goTo("Nível", navRight)
	goTo("Melodia na tela", navRight)
	got := s.Settings()
	if got.Transpose != 1 || got.Speed != 80 || got.Effect != voice.Tuned || got.VoiceVolume != 80 || !got.Record || got.Preset != scoring.PresetHard || !got.Waves {
		t.Errorf("escolhas = %+v", got)
	}
	m.row = 0
	m.navigate(navUp, s.setOption)
	if m.row != len(options)-1 {
		t.Error("subir da primeira linha deveria ir para a última")
	}
	if m.navigate(navBack, s.setOption); m.open {
		t.Error("voltar deveria fechar o menu")
	}
}

func TestMenuWithMouse(t *testing.T) {
	s := newTestSelectScreen(testItems())
	m := Menu{open: true}
	row := rowOf("Velocidade")
	y := menuRowY(row) + menuRowH/2
	m.pointAt(menuX+50, y, 0, s.setOption)
	if m.row != row || s.Settings().Speed != 100 {
		t.Errorf("passar o mouse só escolhe a linha: %d, %d%%", m.row, s.Settings().Speed)
	}
	m.pointAt(menuX+50, y, 1, s.setOption)
	if s.Settings().Speed != 110 {
		t.Errorf("clique: %d%%", s.Settings().Speed)
	}
	m.pointAt(menuX+menuW-menuPadding-menuValueW+5, y, 1, s.setOption)
	m.pointAt(menuX+50, y, -1, s.setOption)
	if s.Settings().Speed != 90 {
		t.Errorf("seta da esquerda e botão direito deveriam voltar: %d%%", s.Settings().Speed)
	}
	if m.pointAt(menuX-20, y, 1, s.setOption); m.open {
		t.Error("clicar fora deveria fechar")
	}
}

func TestMenuFits(t *testing.T) {
	fonts := NewFonts()
	if bottom := menuRowY(len(options)-1) + menuRowH; bottom > menuY+menuH-46 {
		t.Errorf("as linhas vão até %d, por cima da explicação", bottom)
	}
	for _, opt := range options {
		s := Settings{Timbre: synth.TimbreReal, Speed: 100, VoiceVolume: 100, Preset: scoring.PresetEasy}
		if opt.active != nil && menuInactiveHint[opt.label] == "" {
			t.Errorf("%s: falta dizer por que não faz diferença", opt.label)
		}
		for range 15 { // passa por todos os valores
			if w := text.Advance(opt.value(s), fonts.Header); w > menuValueW-2*menuArrowW {
				t.Fatalf("%s: %q não cabe", opt.label, opt.value(s))
			}
			if w := text.Advance(opt.hint(s), fonts.Header); w > menuW-2*menuPadding {
				t.Fatalf("%s: a explicação %q não cabe", opt.label, opt.hint(s))
			}
			opt.change(&s, 1)
		}
	}
}

func TestVoiceOutputCycles(t *testing.T) {
	s := Settings{Outputs: []string{"TV", "Alto-falantes"}}
	change := options[rowOf("Saída da voz")].change
	for _, want := range []string{"TV", "Alto-falantes", ""} {
		if change(&s, 1); s.VoiceOutput != want {
			t.Errorf("saída %q, esperada %q", s.VoiceOutput, want)
		}
	}
	s.VoiceOutput = "desligada da tomada"
	if change(&s, 1); s.VoiceOutput != "TV" {
		t.Errorf("de uma saída que sumiu: %q", s.VoiceOutput)
	}
}

func TestOnlySoundChangesRestart(t *testing.T) {
	base := Settings{Timbre: synth.TimbreReal, Speed: 100, Preset: scoring.PresetEasy}
	for label, want := range map[string]bool{
		"Tom": true, "Velocidade": true, "Timbre": true, "Melodia guia": true, "Dar nota": true,
		"Efeito na voz": false, "Volume da voz": false, "Nível": false, "Melodia na tela": false, "Vídeos da plateia": false,
	} {
		s := base
		options[rowOf(label)].change(&s, 1)
		if s.needsRestart(base) != want {
			t.Errorf("%s: recomeçar = %v", label, !want)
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
		t.Errorf("dois vídeos de 1 s ficaram %d quadros", ticks)
	}
}

func TestPhoneSingerGetsOriginalTone(t *testing.T) {
	a := NewApp(t.TempDir(), playback.Options{}, scoring.PresetEasy, nil)
	a.profile = &profile.Profile{}
	a.sel = NewSelectScreen(testItems(), Settings{Transpose: 3, Speed: 90})
	a.crowd = newCrowd(a.sel.fonts, testItems())
	a.play(party.Request{Song: testItems()[0], Singer: "Ana"})
	if s := a.sel.Settings(); s.Transpose != 0 || s.Speed != 100 {
		t.Errorf("a Ana começou com tom %+d e velocidade %d%%", s.Transpose, s.Speed)
	}
	a.sel.settings.Transpose = -2 // mudou pelo celular
	a.backHome()
	if s := a.sel.Settings(); s.Transpose != 3 || s.Speed != 90 {
		t.Errorf("as escolhas da tela deveriam voltar: %+d, %d%%", s.Transpose, s.Speed)
	}
}

func TestVoiceReturnStartsOff(t *testing.T) {
	s := NewSelectScreen(nil, Settings{}).Settings()
	v := newVoiceReturn()
	if v.apply(s, Settings{}); v.on || v.busy != nil {
		t.Error("sem escolha salva, o microfone não pode sair pela caixa de som")
	}
}
