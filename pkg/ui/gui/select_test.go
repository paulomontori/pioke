package gui

import (
	"slices"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"pioke/pkg/playback"
	"pioke/pkg/scoring"
	"pioke/pkg/song"
	"pioke/pkg/synth"
)

func testItems() []song.SongMetadata {
	return []song.SongMetadata{
		{FilePath: "songs/a.yaml", Title: "A", Artist: "Artist A", BPM: 90, Key: "C"},
		{FilePath: "songs/b.yaml", Title: "B", Artist: "Artist B", BPM: 100, Key: "D"},
		{FilePath: "songs/c.yaml", Title: "C", Artist: "Artist C", BPM: 110, Key: "E"},
	}
}

func newTestSelectScreen(items []song.SongMetadata) *SelectScreen {
	return NewSelectScreen(items, Settings{Timbre: synth.TimbreAdditive, Guide: 100, Preset: scoring.PresetMedium})
}

func TestSelectScreenMoveSelectionWrapsAround(t *testing.T) {
	s := newTestSelectScreen(testItems()) // 3 itens: índices 0,1,2

	s.MoveSelection(-1)
	if s.selected != 2 {
		t.Errorf("esperado dar a volta pro último item (2) ao subir do topo, obtido %d", s.selected)
	}

	s.MoveSelection(1)
	if s.selected != 0 {
		t.Fatalf("esperado voltar pro primeiro item (0), obtido %d", s.selected)
	}

	s.MoveSelection(-1)
	s.MoveSelection(-1)
	if s.selected != 1 {
		t.Errorf("esperado selected=1 após duas voltas pra trás a partir de 0, obtido %d", s.selected)
	}

	s.MoveSelection(2)
	if s.selected != 0 {
		t.Errorf("esperado dar a volta pro primeiro item (0) ao passar do fim, obtido %d", s.selected)
	}
}

func TestSelectScreenMoveSelectionEmptyList(t *testing.T) {
	s := newTestSelectScreen(nil)
	s.MoveSelection(1)
	if s.selected != 0 {
		t.Errorf("esperado selected=0 com lista vazia, obtido %d", s.selected)
	}
}

func TestSelectScreenConfirm(t *testing.T) {
	s := newTestSelectScreen(testItems())
	s.MoveSelection(1)

	chosen := s.Confirm()
	if chosen == nil || chosen.Title != "B" {
		t.Fatalf("esperado música 'B', obtido %v", chosen)
	}
}

func TestSelectScreenConfirmEmptyList(t *testing.T) {
	s := newTestSelectScreen(nil)
	if chosen := s.Confirm(); chosen != nil {
		t.Errorf("esperado nil com lista vazia, obtido %v", chosen)
	}
}

func TestSelectScreenHitTest(t *testing.T) {
	s := newTestSelectScreen(testItems())

	if row := s.HitTest(50, 0); row != -1 {
		t.Errorf("esperado -1 acima da lista, obtido %d", row)
	}

	if row := s.HitTest(50, selectListStartY); row != 0 {
		t.Errorf("esperado linha 0, obtido %d", row)
	}

	if row := s.HitTest(50, selectListStartY+rowHeight+1); row != 1 {
		t.Errorf("esperado linha 1, obtido %d", row)
	}

	if row := s.HitTest(50, selectListStartY+rowHeight*len(testItems())); row != -1 {
		t.Errorf("esperado -1 abaixo da última linha, obtido %d", row)
	}
}

// press simula uma sequência de teclas e retorna a última ação pedida.
func press(s *SelectScreen, keys ...navKey) action {
	last := actionNone
	for _, k := range keys {
		if act := s.Navigate(k); act != actionNone {
			last = act
		}
	}
	return last
}

func TestExportButton(t *testing.T) {
	s := newTestSelectScreen(testItems())
	if got := press(s, navDown, navRight, navConfirm); got != actionExport || s.Confirm().Title != "B" {
		t.Errorf("▶ e OK deveriam exportar a música B: ação %d, música %s", got, s.Confirm().Title)
	}
	for _, back := range []navKey{navLeft, navBack, navUp, navDown} {
		press(s, navRight)
		if got := press(s, back, navConfirm); got != actionPlay {
			t.Errorf("tecla %d deveria sair do botão: ação %d", back, got)
		}
	}

	y := selectListStartY + rowHeight + 5
	if got := s.PointAt(exportX+10, y, true); got != actionExport || s.selected != 1 {
		t.Errorf("clique no botão: ação %d, linha %d", got, s.selected)
	}
	if got := s.PointAt(100, y, true); got != actionPlay {
		t.Errorf("clique no título: ação %d", got)
	}
	if got := press(newTestSelectScreen(nil), navRight, navConfirm); got != actionNone {
		t.Errorf("lista vazia: ação %d", got)
	}
}

// Tudo precisa ser alcançável só com as setas e OK de um controle remoto.
func TestOptionsReachableWithRemote(t *testing.T) {
	s := newTestSelectScreen(testItems())

	if press(s, navUp, navRight, navConfirm, navRight, navPrevious, navPrevious, navRight, navConfirm, navRight, navConfirm, navRight, navConfirm, navRight, navConfirm) != actionNone {
		t.Error("mudar opções não deveria tocar uma música")
	}
	got := s.Settings()
	if got.Timbre != synth.TimbreKarplus || got.Guide != 0 || !got.Record || got.Preset != scoring.PresetHard || got.Transpose != 1 || got.Speed != 80 {
		t.Errorf("escolhas = %+v", got)
	}
	press(s, navConfirm)
	if s.Settings().Preset != scoring.PresetEasy {
		t.Error("o nível deveria dar a volta para fácil")
	}

	press(s, navRight, navConfirm, navRight) // a visão por artista é a última
	if s.focusedOption != len(options)-1 || !s.Settings().ByArtist {
		t.Errorf("foco em %d, por artista %v", s.focusedOption, s.Settings().ByArtist)
	}

	press(s, navDown)
	if s.focusedOption != -1 || s.selected != 0 {
		t.Errorf("descer deveria voltar à primeira música: foco %d, música %d", s.focusedOption, s.selected)
	}
	if press(s, navDown, navConfirm) != actionPlay || s.Confirm().Title != "B" {
		t.Error("de volta à lista, OK deveria tocar a música selecionada")
	}
}

func TestOptionsWithMouse(t *testing.T) {
	s := newTestSelectScreen(testItems())
	left, y, _, h := optionBox(5)
	x := left + 10
	if s.PointAt(x, y, true) != actionNone || !s.Settings().Record {
		t.Errorf("clicar em DAR NOTA deveria só ligar a opção: %+v", s.Settings())
	}
	s.PointAt(100, selectListStartY+5, false)
	if s.focusedOption != -1 {
		t.Error("mover o mouse para a lista deveria tirar o foco das opções")
	}
	if optionAt(firstOptionX()-1, y) != -1 || optionAt(x, y+h) != -1 {
		t.Error("fora da barra não há opção")
	}
}

func TestSettingsApplyToPlayback(t *testing.T) {
	got := Settings{Timbre: synth.TimbreKarplus, Record: true, Transpose: -2, Speed: 90}.apply(playback.Options{SongFile: "x"})
	want := playback.Options{Timbre: synth.TimbreKarplus, Record: true, NoGuide: true, Transpose: -2, Speed: 90, SongFile: "x"}
	if got != want {
		t.Errorf("opções = %+v, esperado %+v", got, want)
	}
}

func TestSelectScreenScrollKeepsSelectionVisible(t *testing.T) {
	items := make([]song.SongMetadata, visibleRows+5)
	for i := range items {
		items[i] = song.SongMetadata{FilePath: "songs/x.yaml", Title: "Song"}
	}
	s := newTestSelectScreen(items)

	for range visibleRows + 3 {
		s.MoveSelection(1)
	}

	if s.selected < s.scrollOffset || s.selected >= s.scrollOffset+visibleRows {
		t.Fatalf("seleção (%d) saiu da janela visível [%d, %d)", s.selected, s.scrollOffset, s.scrollOffset+visibleRows)
	}

	// volta exatamente até o índice 0 (sem dar a volta pra ponta oposta, que é testado à parte em
	// TestSelectScreenMoveSelectionWrapsAround).
	for range visibleRows + 3 {
		s.MoveSelection(-1)
	}
	if s.selected != 0 {
		t.Fatalf("esperado selected=0, obtido %d", s.selected)
	}
	if s.scrollOffset != 0 {
		t.Errorf("esperado scrollOffset=0 ao voltar pro topo, obtido %d", s.scrollOffset)
	}
}

// Regressão: artista/título com espaço em branco estranho (quebra de linha embutida por algum
// exportador de partitura) não deve virar texto multi-linha que atropela a linha vizinha na lista.
func TestBuildSongLabelCollapsesWhitespace(t *testing.T) {
	item := song.SongMetadata{Title: "Antigo Lugar", Artist: "Música de\nCARLOS NIEHUES\nMARCOS VENICIUS"}
	label := buildSongLabel(item)
	if strings.ContainsAny(label, "\n\r\t") {
		t.Fatalf("label não deveria conter quebras de linha/tabs: %q", label)
	}
	if label != "Antigo Lugar · Música de CARLOS NIEHUES MARCOS VENICIUS" {
		t.Errorf("esperava espaços colapsados numa linha só, obtido %q", label)
	}
}

func TestTruncateToWidthKeepsShortStringsUnchanged(t *testing.T) {
	fonts := NewFonts()
	if got := truncateToWidth("curto", fonts.Preview, 10000); got != "curto" {
		t.Errorf("string curta não deveria ser truncada, obtido %q", got)
	}
}

func TestTruncateToWidthShrinksLongStrings(t *testing.T) {
	fonts := NewFonts()
	long := strings.Repeat("um texto bem longo ", 20)
	got := truncateToWidth(long, fonts.Preview, 200)
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("esperava reticências no fim do texto truncado, obtido %q", got)
	}
	if text.Advance(got, fonts.Preview) > 200 {
		t.Errorf("texto truncado ainda excede maxWidth: %q", got)
	}
}

func TestIdleMouseDoesNotOverrideKeyboard(t *testing.T) {
	items := []song.SongMetadata{{Title: "A"}, {Title: "B"}, {Title: "C"}}
	s := newTestSelectScreen(items)
	const x, y = 100, selectListStartY + 5 // sobre a primeira linha

	s.PointAt(x, y, false)
	s.MoveSelection(2)
	s.PointAt(x, y, false)
	if s.selected != 2 {
		t.Errorf("mouse parado mudou a seleção para %d", s.selected)
	}

	s.PointAt(x, y+rowHeight, false)
	if s.selected != 1 {
		t.Errorf("mover o mouse deveria selecionar a linha 1, obtido %d", s.selected)
	}

	s.MoveSelection(1)
	if s.PointAt(x, y+rowHeight, true) != actionPlay || s.selected != 1 {
		t.Errorf("clique com o mouse parado deveria confirmar a linha 1, obtido %d", s.selected)
	}
	if s.PointAt(x, 5, true) != actionNone {
		t.Error("clique fora da lista não deveria confirmar")
	}
}

func TestToneAndSpeedWrapAround(t *testing.T) {
	tone, speed := options[1], options[2]
	s := Settings{Speed: 100}
	for step, want := range map[int][]int{1: {6, -6, -5}, -1: {-6, 6, 5}} {
		s.Transpose = 0
		var got []int
		for i := range 8 {
			tone.change(&s, step)
			if i >= 5 {
				got = append(got, s.Transpose)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("passo %d: tons %v, esperado %v", step, got, want)
		}
	}
	for _, tc := range []struct{ from, step, want int }{{100, 1, 110}, {100, -1, 90}, {150, 1, 50}, {50, -1, 150}, {85, 1, 90}, {85, -1, 80}} {
		s.Speed = tc.from
		if speed.change(&s, tc.step); s.Speed != tc.want {
			t.Errorf("velocidade %d passo %d = %d, esperado %d", tc.from, tc.step, s.Speed, tc.want)
		}
	}
}

func TestOptionValuesFitTheirBoxes(t *testing.T) {
	fonts := NewFonts()
	for _, opt := range options {
		s := Settings{Timbre: synth.TimbreReal, Speed: 100, Preset: scoring.PresetEasy}
		for range 15 { // passa por todos os valores
			for _, line := range []struct {
				text string
				face *text.GoTextFace
			}{{opt.label, fonts.Small}, {opt.value(s), fonts.Header}} {
				if w := text.Advance(line.text, line.face); w > float64(opt.width-2*optionPadding) {
					t.Fatalf("%q tem %.0f pixels e não cabe na caixa de %s", line.text, w, opt.label)
				}
			}
			opt.change(&s, 1)
		}
	}
	if left := float64(sidePadding+logoDisplayWidth+20) + text.Advance(songCount(9999), fonts.Header); float64(firstOptionX()) < left+10 {
		t.Errorf("a barra começa em %d, por cima do título, que vai até %.0f", firstOptionX(), left)
	}
}

func TestSearch(t *testing.T) {
	s := newTestSelectScreen([]song.SongMetadata{
		{Title: "Manhã de Amor", Artist: "Chiquinha Gonzaga"}, {Title: "Roda, Ioiô", Artist: "Chiquinha Gonzaga"}, {Title: "Jingle Bells", Artist: "James Pierpont"},
	})
	s.MoveSelection(2)
	for query, want := range map[string]int{"": 3, "MANHA": 1, "chiquinha": 2, "gonzaga ioio": 1, "bells amor": 0, "  ": 3} {
		s.SetQuery(query)
		if len(s.items) != want || len(s.labels) != want || s.selected != 0 {
			t.Errorf("busca %q achou %d músicas (linha %d), esperado %d", query, len(s.items), s.selected, want)
		}
	}

	s.SetQuery("jingle")
	if press(s, navConfirm) != actionPlay || s.Confirm().Title != "Jingle Bells" {
		t.Errorf("Enter deveria tocar a música encontrada, e não %v", s.Confirm())
	}
	s.SetQuery("nada disso")
	if press(s, navConfirm) != actionNone || press(s, navRight, navConfirm) != actionNone {
		t.Error("sem resultado não há o que tocar")
	}
	press(s, navBack)
	if s.query != "" || len(s.items) != 3 {
		t.Error("Esc deveria limpar a busca")
	}
}

func TestChangeOptionDuringSong(t *testing.T) {
	s := newTestSelectScreen(testItems())
	if got := s.changeOption(optionTone, -1); got != "TOM -1" || s.Settings().Transpose != -1 {
		t.Errorf("tom: %q, %+v", got, s.Settings())
	}
	s.changeOption(optionTone, 1)
	if got := s.changeOption(optionTone, 1); got != "TOM +1" {
		t.Errorf("tom: %q", got)
	}
	if got := s.changeOption(optionSpeed, -1); got != "VELOCIDADE 90%" || s.Settings().Speed != 90 {
		t.Errorf("velocidade: %q, %+v", got, s.Settings())
	}
}

func TestLyricsOnlyFilter(t *testing.T) {
	s := newTestSelectScreen([]song.SongMetadata{
		{Title: "Estudo", FilePath: "1"}, {Title: "Roda", FilePath: "2", HasLyrics: true}, {Title: "Tema", FilePath: "3"}, {Title: "Tema cantado", FilePath: "4", HasLyrics: true},
	})
	s.MoveSelection(3)
	s.setOption(0, 1)
	if len(s.items) != 2 || s.Confirm().Title != "Tema cantado" {
		t.Errorf("com letra: %d músicas, selecionada %v", len(s.items), s.Confirm())
	}
	s.SetQuery("tema")
	if len(s.items) != 1 {
		t.Errorf("busca com o filtro achou %d músicas, esperado 1", len(s.items))
	}
	s.SetQuery("estudo")
	if press(s, navConfirm) != actionNone {
		t.Error("a música sem letra deveria estar escondida")
	}
	// Mesmo com a lista vazia dá para chegar à opção e desligar o filtro.
	press(s, navUp, navConfirm)
	if s.Settings().LyricsOnly || len(s.items) != 1 {
		t.Errorf("filtro desligado: %+v, %d músicas", s.Settings(), len(s.items))
	}
}

func firstOptionX() int {
	x, _, _, _ := optionBox(0)
	return x
}

func TestViewByArtist(t *testing.T) {
	s := newTestSelectScreen([]song.SongMetadata{
		{Title: "Ave Maria", Artist: "Schubert", FilePath: "1"}, {Title: "Baião", FilePath: "2"}, {Title: "Manhã", Artist: "Chiquinha  Gonzaga", FilePath: "3"}, {Title: "Roda", Artist: "chiquinha gonzaga", FilePath: "4"},
	})
	s.MoveSelection(3)
	s.toggleView()
	var got []string
	for i, item := range s.items {
		if s.startsArtist(i) {
			got = append(got, "["+s.artists[i]+"]")
		}
		got = append(got, item.Title)
	}
	want := []string{"[Chiquinha Gonzaga]", "Manhã", "Roda", "[Schubert]", "Ave Maria", "[Sem artista]", "Baião"}
	if !slices.Equal(got, want) {
		t.Errorf("por artista: %q", got)
	}
	if s.Confirm().Title != "Roda" || s.labels[1] != "Roda" {
		t.Errorf("a seleção deveria seguir a música: %v, %q", s.Confirm(), s.labels)
	}

	s.MoveSelection(-1)
	s.toggleView()
	s.toggleView()
	if s.selected != 0 {
		t.Errorf("quem está no topo deveria continuar no topo, e não em %d", s.selected)
	}

	s.SetQuery("gonzaga")
	if len(s.items) != 2 || len(s.artists) != 2 {
		t.Errorf("busca por artista achou %d músicas", len(s.items))
	}
	s.SetQuery("")
	x, y, _, _ := optionBox(len(options) - 1)
	s.PointAt(x+5, y+5, true) // o botão ao lado da busca
	if s.Settings().ByArtist || s.items[0].Title != "Ave Maria" || s.artists != nil {
		t.Errorf("de volta à ordem por música: %+v", s.items)
	}
}
