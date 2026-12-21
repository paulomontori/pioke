package gui

import (
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"pioke/pkg/song"
)

const (
	logoDisplayHeight = 56
	logoDisplayWidth  = 52 // ~168/178 de logoDisplayHeight, arredondado

	selectHeaderY    = 20
	selectListStartY = 130
	selectListBottom = 660

	// rowHeight é o espaçamento vertical, em pixels, entre cada linha visível da lista de músicas
	// — usado tanto pra desenhar quanto pra converter a posição do mouse em índice de linha
	// (HitTest).
	rowHeight = 34
)

// visibleRows é quantas linhas da lista cabem na área reservada pra ela — o resto rola por cima
// (ver scrollOffset), em vez de estourar a tela quando a biblioteca tem muitas músicas.
var visibleRows = (selectListBottom - selectListStartY) / rowHeight

// SelectScreen exibe a lista de músicas da biblioteca e uma barra de opções (ver options), e permite
// escolher por mouse, teclado ou controle remoto de TV. Um controle só tem setas + OK/voltar, então
// tudo é alcançável assim: subir a partir da primeira música leva às opções, ◀/▶ andam entre elas,
// OK muda a opção em foco e descer volta à lista. A navegação é mantida separada da leitura de input
// do Ebiten (Update) para poder ser testada sem um game loop rodando.
type SelectScreen struct {
	items  []song.SongMetadata
	labels []string // "Título · Artista", já truncado pra largura da tela

	selected     int
	scrollOffset int

	// última posição conhecida do mouse (ver PointAt)
	mouseX, mouseY int
	mouseSeen      bool

	settings      Settings
	focusedOption int // opção em foco, ou -1 com o foco na lista

	fonts *Fonts
}

// NewSelectScreen cria uma tela de seleção para os itens informados (tipicamente o resultado de
// song.Library.Scan()), com settings como escolhas iniciais (normalmente vindas das flags da CLI).
func NewSelectScreen(items []song.SongMetadata, settings Settings) *SelectScreen {
	fonts := NewFonts()
	maxLabelWidth := float64(screenWidth - 2*sidePadding)

	labels := make([]string, len(items))
	for i, item := range items {
		labels[i] = truncateToWidth(buildSongLabel(item), fonts.Preview, maxLabelWidth)
	}

	return &SelectScreen{
		items:         items,
		labels:        labels,
		settings:      settings,
		focusedOption: -1,
		fonts:         fonts,
	}
}

// buildSongLabel monta o texto de exibição de uma música (só título e artista — BPM/tom não
// ajudam a escolher uma música pra cantar, então ficam de fora pra manter a lista limpa),
// colapsando qualquer espaço em branco (inclusive quebras de linha, que alguns exportadores de
// partitura deixam em créditos de compositor) numa linha só — sem isso, um artista com texto
// multi-linha atropelava as linhas vizinhas na lista.
func buildSongLabel(item song.SongMetadata) string {
	label := item.Title
	if item.Artist != "" {
		label += " · " + item.Artist
	}
	return strings.Join(strings.Fields(label), " ")
}

// truncateToWidth encurta s (preservando o início, que é a parte mais identificável de um título)
// até caber em maxWidth, acrescentando "…" quando precisa cortar.
func truncateToWidth(s string, face *text.GoTextFace, maxWidth float64) string {
	if text.Advance(s, face) <= maxWidth {
		return s
	}
	runes := []rune(s)
	for len(runes) > 0 {
		runes = runes[:len(runes)-1]
		candidate := string(runes) + "…"
		if text.Advance(candidate, face) <= maxWidth {
			return candidate
		}
	}
	return "…"
}

// MoveSelection desloca o item selecionado por delta (positivo desce, negativo sobe), dando a
// volta nas pontas da lista (da última música pra primeira, e vice-versa) e rolando a janela
// visível (scrollOffset) pra manter a seleção sempre à vista. Não faz nada se a lista estiver
// vazia.
func (s *SelectScreen) MoveSelection(delta int) {
	n := len(s.items)
	if n == 0 {
		return
	}
	s.selected = ((s.selected+delta)%n + n) % n
	s.ensureSelectedVisible()
}

func (s *SelectScreen) ensureSelectedVisible() {
	if s.selected < s.scrollOffset {
		s.scrollOffset = s.selected
	}
	if s.selected >= s.scrollOffset+visibleRows {
		s.scrollOffset = s.selected - visibleRows + 1
	}
}

// Confirm retorna a música atualmente selecionada, ou nil se a lista estiver vazia.
func (s *SelectScreen) Confirm() *song.SongMetadata {
	if len(s.items) == 0 {
		return nil
	}
	item := s.items[s.selected]
	return &item
}

// Settings retorna as escolhas atuais.
func (s *SelectScreen) Settings() Settings { return s.settings }

// navKey é um comando de navegação, comum ao teclado e aos controles remotos.
type navKey int

const (
	navUp navKey = iota
	navDown
	navLeft
	navRight
	navConfirm
	navBack
)

// Navigate aplica um comando de navegação e informa se ele confirmou a música selecionada.
func (s *SelectScreen) Navigate(key navKey) bool {
	if s.focusedOption < 0 {
		switch key {
		case navUp:
			if s.selected == 0 {
				s.focusedOption = 0
			} else {
				s.MoveSelection(-1)
			}
		case navDown:
			s.MoveSelection(1)
		case navConfirm:
			return true
		}
		return false
	}

	switch key {
	case navLeft:
		s.focusedOption = max(s.focusedOption-1, 0)
	case navRight:
		s.focusedOption = min(s.focusedOption+1, len(options)-1)
	case navConfirm:
		options[s.focusedOption].next(&s.settings)
	case navDown, navBack:
		s.focusedOption = -1
	}
	return false
}

// HitTest converte uma posição de mouse (x, y) no índice (absoluto, em s.items) da linha da lista
// sob o cursor, ou -1 se não houver nenhuma linha visível naquela posição.
func (s *SelectScreen) HitTest(x, y int) int {
	if y < selectListStartY {
		return -1
	}
	row := (y-selectListStartY)/rowHeight + s.scrollOffset
	if row < s.scrollOffset || row >= s.scrollOffset+visibleRows || row >= len(s.items) {
		return -1
	}
	return row
}

// PointAt atualiza a seleção a partir do mouse em (x, y) e informa se o clique confirmou uma
// música. Só passar o mouse seleciona a linha, mas um mouse parado não mexe na seleção: senão ele
// desfaria, a cada frame, o que a pessoa escolheu pelas setas.
func (s *SelectScreen) PointAt(x, y int, clicked bool) bool {
	moved := s.mouseSeen && (x != s.mouseX || y != s.mouseY)
	s.mouseX, s.mouseY, s.mouseSeen = x, y, true
	if !moved && !clicked {
		return false
	}
	if i := optionAt(x, y); i >= 0 {
		s.focusedOption = i
		if clicked {
			options[i].next(&s.settings)
		}
		return false
	}
	row := s.HitTest(x, y)
	if row < 0 {
		return false
	}
	s.focusedOption = -1
	s.selected = row
	return clicked
}

var navKeys = map[ebiten.Key]navKey{
	ebiten.KeyUp:     navUp,
	ebiten.KeyDown:   navDown,
	ebiten.KeyLeft:   navLeft,
	ebiten.KeyRight:  navRight,
	ebiten.KeyEnter:  navConfirm,
	ebiten.KeyEscape: navBack,
}

// Update lê teclado e mouse; retorna a música escolhida quando o usuário confirma a seleção (Enter
// ou clique em uma linha), e nil em qualquer outro caso (inclusive quando só uma opção mudou).
func (s *SelectScreen) Update() *song.SongMetadata {
	for _, key := range inpututil.AppendJustPressedKeys(nil) {
		if nav, ok := navKeys[key]; ok && s.Navigate(nav) {
			return s.Confirm()
		}
	}

	mx, my := ebiten.CursorPosition()
	if s.PointAt(mx, my, inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)) {
		return s.Confirm()
	}
	return nil
}

func (s *SelectScreen) Draw(screen *ebiten.Image) {
	screen.Fill(ColorBackground)

	s.drawHeader(screen)
	drawOptions(screen, s.fonts, s.settings, s.focusedOption)
	s.drawList(screen)
	s.drawFooter(screen)
}

func (s *SelectScreen) drawHeader(screen *ebiten.Image) {
	logoOpts := &ebiten.DrawImageOptions{}
	logoBounds := logoImage.Bounds()
	scale := float64(logoDisplayHeight) / float64(logoBounds.Dy())
	logoOpts.GeoM.Scale(scale, scale)
	logoOpts.GeoM.Translate(sidePadding, selectHeaderY)
	screen.DrawImage(logoImage, logoOpts)

	textX := float64(sidePadding + logoDisplayWidth + 20)
	drawTextAt(screen, "PioKe", s.fonts.Line, ColorSung, textX, selectHeaderY, text.AlignStart, text.AlignStart)
	drawTextAt(screen, "Escolha uma música", s.fonts.Header, ColorHeader, textX, selectHeaderY+52, text.AlignStart, text.AlignStart)
}

func (s *SelectScreen) drawList(screen *ebiten.Image) {
	if len(s.items) == 0 {
		drawTextAt(screen, "Nenhuma música encontrada.", s.fonts.Preview, ColorUpcoming, sidePadding, selectListStartY, text.AlignStart, text.AlignStart)
		return
	}

	end := min(s.scrollOffset+visibleRows, len(s.items))
	for i := s.scrollOffset; i < end; i++ {
		y := selectListStartY + (i-s.scrollOffset)*rowHeight

		// A cor sozinha já marca a linha selecionada (sem precisar de um prefixo "> " de texto,
		// que lembra terminal e pesa a lista).
		col := ColorHeader
		if i == s.selected && s.focusedOption < 0 {
			col = ColorCurrent
		}
		drawTextAt(screen, s.labels[i], s.fonts.Preview, col, sidePadding, float64(y), text.AlignStart, text.AlignStart)
	}
}

func (s *SelectScreen) drawFooter(screen *ebiten.Image) {
	hint := "↑ ↓ navegar   Enter tocar   ↑ na primeira música: opções"
	if s.focusedOption >= 0 {
		hint = "← → escolher opção   Enter mudar   ↓ voltar às músicas"
	}
	drawTextAt(screen, hint, s.fonts.Small, ColorProgressText, sidePadding, selectListBottom+16, text.AlignStart, text.AlignStart)
}
