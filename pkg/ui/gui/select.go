package gui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"pioke/pkg/song"
	"pioke/pkg/voice"
)

const (
	logoDisplayHeight = 56
	logoDisplayWidth  = 52 // ~168/178 de logoDisplayHeight, arredondado

	selectHeaderY    = 20
	selectListStartY = 144
	selectListBottom = 660

	// rowHeight é o espaçamento vertical, em pixels, entre cada linha visível da lista de músicas
	// — usado tanto pra desenhar quanto pra converter a posição do mouse em índice de linha
	// (HitTest).
	rowHeight = 34

	// listRight é onde a lista acaba: à direita dela fica o QR code dos celulares.
	listRight = qrX - 60

	// Botão de exportar, no fim da linha selecionada.
	exportLabel = "Exportar MP3"
	exportW     = 150
	exportX     = listRight - exportW

	artistTitleX = 330 // onde começam os títulos na visão por artista
)

// visibleRows é quantas linhas da lista cabem na área reservada pra ela — o resto rola por cima
// (ver scrollOffset), em vez de estourar a tela quando a biblioteca tem muitas músicas.
var visibleRows = (selectListBottom - selectListStartY) / rowHeight

// topButton é um botão acima da lista.
type topButton int

const (
	topNone topButton = iota - 1
	topMenu           // abre as configurações
	topView           // ver por música ou por artista
	topButtons
)

// topBox retorna a área de um botão de cima.
func topBox(b topButton) (x, y, w, h int) {
	if b == topView {
		return searchX + searchW + 8, searchY, 210, searchH
	}
	return screenWidth - sidePadding - 230, 26, 230, 48
}

func topAt(x, y int) topButton {
	for b := range topButtons {
		if bx, by, w, h := topBox(b); x >= bx && x < bx+w && y >= by && y < by+h {
			return b
		}
	}
	return topNone
}

// SelectScreen exibe a lista de músicas da biblioteca e permite
// escolher por mouse, teclado ou controle remoto de TV. Um controle só tem setas + OK/voltar, então
// tudo é alcançável assim: subir a partir da primeira música leva às configurações e à ordem da lista,
// ◀/▶ andam entre as duas, OK aciona e descer volta à lista. Na lista, ▶ leva ao botão de exportar da música. A navegação é mantida separada da leitura de input
// do Ebiten (Update) para poder ser testada sem um game loop rodando.
type SelectScreen struct {
	all    []song.SongMetadata // a biblioteca inteira; items são as que passam pelos filtros
	query  string
	items  []song.SongMetadata
	labels []string // "Título · Artista", ou só o título na visão por artista, já truncado pra largura da tela
	// artists é o nome do artista de cada música, já truncado; nil fora da visão por artista.
	artists []string

	selected     int
	scrollOffset int

	// última posição conhecida do mouse (ver PointAt)
	mouseX, mouseY int
	mouseSeen      bool

	pressed     scrollPart // parte da barra de rolagem sob o botão do mouse apertado
	wheelRest   float64    // fração de linha que a roda do mouse ainda deve
	enteredList bool       // a seta para baixo segurada foi a que saiu das opções: não rola a lista

	settings      Settings
	focused       topButton // botão de cima em foco, ou topNone com o foco na lista
	exportFocused bool      // com o foco na lista: no botão de exportar, e não na música

	// best informa o recorde de uma música em um nível; nil se não há recordes.
	best func(songFile, level string) (int, bool)

	fonts *Fonts
}

// NewSelectScreen cria uma tela de seleção para os itens informados (tipicamente o resultado de
// song.Library.Scan()), com settings como escolhas iniciais (normalmente vindas das flags da CLI).
func NewSelectScreen(items []song.SongMetadata, settings Settings) *SelectScreen {
	if settings.Speed == 0 {
		settings.Speed = 100
	}
	if settings.Effect == "" {
		settings.Effect = voice.Off
	}
	if settings.VoiceVolume == 0 {
		settings.VoiceVolume = 100
	}
	fonts := NewFonts()

	s := &SelectScreen{
		all:      items,
		settings: settings,
		focused:  topNone,
		fonts:    fonts,
	}
	s.SetQuery("")
	return s
}

// SetQuery mostra só as músicas que têm todas as palavras de query no título ou no artista, sem
// diferenciar maiúsculas nem acentos.
func (s *SelectScreen) SetQuery(query string) {
	const maxQuery = 40
	if r := []rune(query); len(r) > maxQuery {
		query = string(r[:maxQuery])
	}
	s.query = query
	s.filter()
	s.selected, s.scrollOffset, s.exportFocused = 0, 0, false
}

// filter refaz a lista com a busca e as opções atuais.
func (s *SelectScreen) filter() {
	words := strings.Fields(song.Normalize(s.query))
	s.items = nil
	for _, item := range s.all {
		if s.settings.LyricsOnly && !item.HasLyrics {
			continue
		}
		searchable := song.Normalize(buildSongLabel(item))
		if slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(searchable, w) }) {
			continue
		}
		s.items = append(s.items, item)
	}

	const right = exportX - 160 // onde começa o recorde
	s.labels, s.artists = nil, nil
	if !s.settings.ByArtist {
		for _, item := range s.items {
			s.labels = append(s.labels, truncateToWidth(buildSongLabel(item), s.fonts.Preview, right-sidePadding))
		}
		return
	}
	slices.SortStableFunc(s.items, func(a, b song.SongMetadata) int { // as do mesmo artista seguem por título
		ka, kb := artistKey(a), artistKey(b)
		if (ka == "") != (kb == "") { // sem artista vai para o fim
			return strings.Compare(kb, ka)
		}
		return strings.Compare(ka, kb)
	})
	for _, item := range s.items {
		title := buildSongLabel(song.SongMetadata{Title: item.Title})
		artist := strings.Join(strings.Fields(item.Artist), " ")
		if artist == "" {
			artist = "Sem artista"
		}
		s.labels = append(s.labels, truncateToWidth(title, s.fonts.Preview, right-artistTitleX))
		s.artists = append(s.artists, truncateToWidth(artist, s.fonts.Header, artistTitleX-sidePadding-20))
	}
}

// artistKey agrupa as músicas do mesmo artista, sem diferenciar acentos, maiúsculas e espaços.
func artistKey(item song.SongMetadata) string {
	return strings.Join(strings.Fields(song.Normalize(item.Artist)), " ")
}

// startsArtist informa se a linha i é a primeira visível do artista dela, onde o nome aparece.
func (s *SelectScreen) startsArtist(i int) bool {
	return i == s.scrollOffset || artistKey(s.items[i]) != artistKey(s.items[i-1])
}

// setOption muda a opção i do menu.
func (s *SelectScreen) setOption(i, step int) {
	s.change(func(settings *Settings) { options[i].change(settings, step) })
}

// change muda as escolhas e, se isso afeta a lista, a refaz, mantendo a música selecionada se ela continuar
// lá e não for a primeira.
func (s *SelectScreen) change(f func(*Settings)) {
	before := s.settings
	f(&s.settings)
	if s.settings.LyricsOnly == before.LyricsOnly && s.settings.ByArtist == before.ByArtist {
		return
	}
	current := s.Confirm()
	if s.selected == 0 {
		current = nil // quem está no topo continua no topo
	}
	s.filter()
	s.selected, s.scrollOffset, s.exportFocused = 0, 0, false
	if current != nil {
		s.selected = max(slices.IndexFunc(s.items, func(m song.SongMetadata) bool { return m.FilePath == current.FilePath }), 0)
		s.ensureSelectedVisible()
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

// tailToWidth corta o começo de s até caber em maxWidth: ao digitar, o que importa ver é o fim.
func tailToWidth(s string, face *text.GoTextFace, maxWidth float64) string {
	r := []rune(s)
	for len(r) > 1 && text.Advance(string(r), face) > maxWidth {
		r = r[1:]
	}
	return string(r)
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

// changeOption muda a opção com o rótulo informado e descreve o novo valor (ex: "Tom +2").
func (s *SelectScreen) changeOption(label string, step int) string {
	for _, opt := range options {
		if opt.label == label {
			opt.change(&s.settings, step)
			return label + " " + opt.value(s.settings)
		}
	}
	return ""
}

// navKey é um comando de navegação, comum ao teclado e aos controles remotos.
type navKey int

const (
	navUp navKey = iota
	navDown
	navLeft
	navRight
	navConfirm
	navBack
	navPrevious // só no menu: volta ao valor anterior
)

// action é o que a pessoa pediu para fazer com a música selecionada.
type action int

const (
	actionNone action = iota
	actionPlay
	actionExport
	actionQueue // abrir a fila dos celulares
	actionMenu  // abrir as configurações
)

// confirm retorna a ação do que está em foco na lista.
func (s *SelectScreen) confirm() action {
	switch {
	case len(s.items) == 0:
		return actionNone
	case s.exportFocused:
		return actionExport
	default:
		return actionPlay
	}
}

// Navigate aplica um comando de navegação e retorna a ação que ele pediu, se pediu alguma.
func (s *SelectScreen) Navigate(key navKey) action {
	if s.focused == topNone {
		if key == navConfirm {
			return s.confirm()
		}
		if key == navPrevious {
			return actionNone
		}
		if key == navBack && !s.exportFocused {
			if s.query == "" && s.settings.Party {
				return actionQueue
			}
			s.SetQuery("")
			return actionNone
		}
		s.exportFocused = key == navRight && len(s.items) > 0
		switch key {
		case navUp:
			if s.selected == 0 {
				s.focused = topMenu
			} else {
				s.MoveSelection(-1)
			}
		case navDown:
			s.MoveSelection(1)
		}
		return actionNone
	}

	switch key {
	case navLeft:
		s.focused = max(s.focused-1, 0)
	case navRight:
		s.focused = min(s.focused+1, topButtons-1)
	case navConfirm:
		return s.press(s.focused)
	case navDown, navBack:
		s.focused = topNone
		s.enteredList = key == navDown
	}
	return actionNone
}

// press aciona um botão de cima.
func (s *SelectScreen) press(b topButton) action {
	if b == topMenu {
		return actionMenu
	}
	s.toggleView()
	return actionNone
}

// HitTest converte uma posição de mouse (x, y) no índice (absoluto, em s.items) da linha da lista
// sob o cursor, ou -1 se não houver nenhuma linha visível naquela posição.
func (s *SelectScreen) HitTest(x, y int) int {
	if y < selectListStartY || x < 0 || x >= listRight {
		return -1
	}
	row := (y-selectListStartY)/rowHeight + s.scrollOffset
	if row < s.scrollOffset || row >= s.scrollOffset+visibleRows || row >= len(s.items) {
		return -1
	}
	return row
}

// PointAt atualiza a seleção a partir do mouse em (x, y) e retorna a ação que o clique pediu, se
// pediu alguma. Só passar o mouse seleciona a linha, mas um mouse parado não mexe na seleção: senão ele
// desfaria, a cada frame, o que a pessoa escolheu pelas setas.
func (s *SelectScreen) PointAt(x, y int, clicked bool) action {
	moved := s.mouseSeen && (x != s.mouseX || y != s.mouseY)
	s.mouseX, s.mouseY, s.mouseSeen = x, y, true
	if !moved && !clicked {
		return actionNone
	}
	if clicked && s.settings.Party && x >= qrX && x < qrX+qrSize && y >= selectListStartY && y < listBottom() {
		return actionQueue
	}
	if clicked && (s.pressScroll(x, y) || s.clickSearch(x, y)) {
		return actionNone
	}
	if s.pressed != scrollNone {
		return actionNone // arrastando a barra, o mouse pode passar por cima da lista
	}
	if b := topAt(x, y); b != topNone {
		s.focused = b
		if clicked {
			return s.press(b)
		}
		return actionNone
	}
	row := s.HitTest(x, y)
	if row < 0 {
		return actionNone
	}
	s.focused = topNone
	s.selected = row
	s.exportFocused = x >= exportX && x < exportX+exportW
	if !clicked {
		return actionNone
	}
	return s.confirm()
}

var navKeys = map[ebiten.Key]navKey{
	ebiten.KeyUp:     navUp,
	ebiten.KeyDown:   navDown,
	ebiten.KeyLeft:   navLeft,
	ebiten.KeyRight:  navRight,
	ebiten.KeyEnter:  navConfirm,
	ebiten.KeyEscape: navBack,

	ebiten.KeyMinus:          navPrevious,
	ebiten.KeyNumpadSubtract: navPrevious,
}

// toggleView alterna entre ver por música e por artista.
func (s *SelectScreen) toggleView() {
	s.change(func(settings *Settings) { settings.ByArtist = !settings.ByArtist })
}

// Update lê teclado e mouse e retorna o que fazer com a música selecionada (ver Confirm).
func (s *SelectScreen) Update() action {
	s.updateSearch()
	for _, key := range inpututil.AppendJustPressedKeys(nil) {
		if nav, ok := navKeys[key]; ok {
			if act := s.Navigate(nav); act != actionNone {
				return act
			}
		}
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		s.toggleView()
	}
	s.updateHeld()

	mx, my := ebiten.CursorPosition()
	_, dy := ebiten.Wheel()
	s.wheel(dy, mx, my)
	return s.PointAt(mx, my, inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft))
}

func (s *SelectScreen) Draw(screen *ebiten.Image) {
	screen.Fill(ColorBackground)

	s.drawHeader(screen)
	s.drawTop(screen)
	s.drawSearch(screen)
	s.drawList(screen)
	s.drawScrollbar(screen)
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
	drawTextAt(screen, songCount(len(s.items)), s.fonts.Header, ColorHeader, textX, selectHeaderY+52, text.AlignStart, text.AlignStart)
}

// drawTop desenha os botões de cima e, ao lado das configurações, o tom e a velocidade se não são os da
// música: esquecidos, surpreenderiam o próximo a cantar.
func (s *SelectScreen) drawTop(screen *ebiten.Image) {
	for b := range topButtons {
		bx, by, bw, bh := topBox(b)
		x, y, w, h := float32(bx), float32(by), float32(bw), float32(bh)
		vector.FillRect(screen, x, y, w, h, ColorOptionBG, false)
		col := ColorSung
		if b == s.focused {
			vector.StrokeRect(screen, x, y, w, h, 3, ColorCurrent, false)
			col = ColorCurrent
		}
		middle := float64(y + h/2)
		if b == topMenu {
			drawTextAt(screen, "Configurações", s.fonts.Header, col, float64(x+w/2), middle, text.AlignCenter, text.AlignCenter)
			continue
		}
		drawTextAt(screen, "Ver por:", s.fonts.Small, ColorProgressText, float64(x)+optionPadding, middle, text.AlignStart, text.AlignCenter)
		drawTextAt(screen, either(s.settings.ByArtist, "Artista", "Música"), s.fonts.Header, col, float64(x+w)-optionPadding, middle, text.AlignEnd, text.AlignCenter)
	}
	var changed []string
	if s.settings.Transpose != 0 {
		changed = append(changed, fmt.Sprintf("Tom %+d", s.settings.Transpose))
	}
	if s.settings.Speed != 100 {
		changed = append(changed, fmt.Sprintf("Velocidade %d%%", s.settings.Speed))
	}
	x, y, _, h := topBox(topMenu)
	drawTextAt(screen, strings.Join(changed, "   "), s.fonts.Header, ColorCurrent, float64(x)-20, float64(y)+float64(h)/2, text.AlignEnd, text.AlignCenter)
}

func songCount(n int) string {
	if n == 1 {
		return "1 música"
	}
	return fmt.Sprintf("%d músicas", n)
}

func (s *SelectScreen) drawList(screen *ebiten.Image) {
	if len(s.items) == 0 {
		msg := "Nenhuma música encontrada."
		if s.settings.LyricsOnly {
			msg = "Nenhuma música com letra encontrada. Para ver as outras, mude Músicas nas Configurações."
		}
		drawTextAt(screen, msg, s.fonts.Preview, ColorUpcoming, sidePadding, selectListStartY, text.AlignStart, text.AlignStart)
		return
	}

	end := min(s.scrollOffset+visibleRows, len(s.items))
	for i := s.scrollOffset; i < end; i++ {
		y := selectListStartY + (i-s.scrollOffset)*rowHeight

		// A cor sozinha já marca a linha selecionada (sem precisar de um prefixo "> " de texto,
		// que lembra terminal e pesa a lista).
		col := ColorHeader
		if i == s.selected && s.focused == topNone {
			col = ColorCurrent
			s.drawExportButton(screen, float32(y))
		}
		labelX := float64(sidePadding)
		if s.settings.ByArtist {
			labelX = artistTitleX
			if s.startsArtist(i) {
				if i > s.scrollOffset {
					vector.StrokeLine(screen, sidePadding, float32(y)-2, listRight, float32(y)-2, 1, ColorOptionBG, false)
				}
				drawTextAt(screen, s.artists[i], s.fonts.Header, ColorProgressText, sidePadding, float64(y)+(rowHeight-4)/2, text.AlignStart, text.AlignCenter)
			}
		}
		drawTextAt(screen, s.labels[i], s.fonts.Preview, col, labelX, float64(y), text.AlignStart, text.AlignStart)
		if s.best != nil {
			if best, ok := s.best(s.items[i].FilePath, s.settings.Preset.Name); ok {
				drawTextAt(screen, fmt.Sprintf("Recorde %d", best), s.fonts.Small, ColorGood, exportX-20, float64(y)+(rowHeight-4)/2, text.AlignEnd, text.AlignCenter)
			}
		}
	}
}

func (s *SelectScreen) drawExportButton(screen *ebiten.Image, y float32) {
	const h = rowHeight - 4
	vector.FillRect(screen, exportX, y, exportW, h, ColorOptionBG, false)
	col := ColorSung
	if s.exportFocused {
		vector.StrokeRect(screen, exportX, y, exportW, h, 3, ColorCurrent, false)
		col = ColorCurrent
	}
	drawTextAt(screen, exportLabel, s.fonts.Small, col, exportX+exportW/2, float64(y)+h/2, text.AlignCenter, text.AlignCenter)
}

func (s *SelectScreen) drawFooter(screen *ebiten.Image) {
	hint := "Digite para buscar   Tab música ou artista   ↑ ↓ navegar   Enter tocar   → exportar   F1 configurações"
	if s.settings.Party {
		hint += "   Esc fila dos celulares"
	}
	if s.query != "" {
		hint = "Esc limpar a busca   ↑ ↓ navegar   Enter tocar   → exportar"
	}
	if s.exportFocused {
		hint = "Enter exportar a música em MP3   ← voltar"
	}
	if s.focused != topNone {
		hint = "← → escolher   Enter " + either(s.focused == topMenu, "abrir", "mudar") + "   ↓ voltar às músicas"
	}
	drawTextAt(screen, hint, s.fonts.Small, ColorProgressText, sidePadding, selectListBottom+16, text.AlignStart, text.AlignStart)
}
