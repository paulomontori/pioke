package gui

import (
	"slices"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"pioke/pkg/i18n"
	"pioke/pkg/song"
	"pioke/pkg/voice"
)

const (
	logoDisplayHeight = 56
	logoDisplayWidth  = 52 // ~168/178 of logoDisplayHeight, rounded

	selectHeaderY    = 20
	selectListStartY = 144
	selectListBottom = 660

	// rowHeight is the vertical spacing, in pixels, between the visible rows of the song list. It
	// is used both to draw them and to turn the mouse position into a row index (HitTest).
	rowHeight = 34

	// listRight is where the list ends: to its right is the phones' QR code.
	listRight = qrX - 60

	// Export button, at the end of the selected row.
	exportW = 150
	exportX = listRight - exportW

	artistTitleX = 330 // where the titles start in the by-artist view
)

// visibleRows is how many list rows fit in the area reserved for it. The rest scrolls (see
// scrollOffset) instead of overflowing the screen when the library has many songs.
var visibleRows = (selectListBottom - selectListStartY) / rowHeight

// topButton is a button above the list.
type topButton int

const (
	topNone topButton = iota - 1
	topMenu           // opens the settings
	topView           // view by song or by artist
	topButtons
)

// topBox returns the area of a top button.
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

// SelectScreen shows the library's song list and lets the person choose by mouse, keyboard or TV
// remote. A remote only has arrows + OK/back, so everything can be reached that way: going up from
// the first song leads to the settings and to the list order, ◀/▶ move between the two, OK triggers
// and going down returns to the list. In the list, ▶ leads to the song's export button. Navigation
// is kept apart from reading Ebiten input (Update) so that it can be tested without a running game
// loop.
type SelectScreen struct {
	all    []song.SongMetadata // the whole library; items are the ones that pass the filters
	query  string
	items  []song.SongMetadata
	labels []string // "Title · Artist", or just the title in the by-artist view, already cut to the screen width
	// artists is the artist name of each song, already cut; nil outside the by-artist view.
	artists []string

	selected     int
	scrollOffset int

	// last known mouse position (see PointAt)
	mouseX, mouseY int
	mouseSeen      bool

	pressed     scrollPart // part of the scroll bar under the pressed mouse button
	wheelRest   float64    // fraction of a row that the mouse wheel still owes
	enteredList bool       // the down arrow being held is the one that left the options: it does not scroll the list

	settings      Settings
	focused       topButton // focused top button, or topNone with the focus on the list
	exportFocused bool      // with the focus on the list: on the export button, not on the song

	// best tells the record of a song at a level; nil if there are no records.
	best func(songFile, level string) (int, bool)

	fonts *Fonts
}

// NewSelectScreen creates a selection screen for the given items (typically the result of
// song.Library.Scan()), with settings as the initial choices (normally from the CLI flags).
func NewSelectScreen(items []song.SongMetadata, settings Settings) *SelectScreen {
	if settings.Speed == 0 {
		settings.Speed = 100
	}
	if settings.Language == "" {
		settings.Language = i18n.Current()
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

// SetQuery shows only the songs that have every word of query in the title or artist, ignoring case
// and accents.
func (s *SelectScreen) SetQuery(query string) {
	const maxQuery = 40
	if r := []rune(query); len(r) > maxQuery {
		query = string(r[:maxQuery])
	}
	s.query = query
	s.filter()
	s.selected, s.scrollOffset, s.exportFocused = 0, 0, false
}

// filter rebuilds the list with the current search and options.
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

	const right = exportX - 160 // where the record starts
	s.labels, s.artists = nil, nil
	if !s.settings.ByArtist {
		for _, item := range s.items {
			s.labels = append(s.labels, truncateToWidth(buildSongLabel(item), s.fonts.Preview, right-sidePadding))
		}
		return
	}
	slices.SortStableFunc(s.items, func(a, b song.SongMetadata) int { // songs by the same artist stay in title order
		ka, kb := artistKey(a), artistKey(b)
		if (ka == "") != (kb == "") { // those without an artist go to the end
			return strings.Compare(kb, ka)
		}
		return strings.Compare(ka, kb)
	})
	for _, item := range s.items {
		title := buildSongLabel(song.SongMetadata{Title: item.Title})
		artist := strings.Join(strings.Fields(item.Artist), " ")
		if artist == "" {
			artist = i18n.T("No artist")
		}
		s.labels = append(s.labels, truncateToWidth(title, s.fonts.Preview, right-artistTitleX))
		s.artists = append(s.artists, truncateToWidth(artist, s.fonts.Header, artistTitleX-sidePadding-20))
	}
}

// artistKey groups the songs by the same artist, ignoring accents, case and spaces.
func artistKey(item song.SongMetadata) string {
	return strings.Join(strings.Fields(song.Normalize(item.Artist)), " ")
}

// startsArtist tells whether row i is the first visible one of its artist, where the name appears.
func (s *SelectScreen) startsArtist(i int) bool {
	return i == s.scrollOffset || artistKey(s.items[i]) != artistKey(s.items[i-1])
}

// setOption changes option i of the menu.
func (s *SelectScreen) setOption(i, step int) {
	s.change(func(settings *Settings) { options[i].change(settings, step) })
}

// change changes the choices and, if that affects the list, rebuilds it, keeping the selected song
// if it is still there and was not the first.
func (s *SelectScreen) change(f func(*Settings)) {
	before := s.settings
	f(&s.settings)
	i18n.Set(s.settings.Language)
	if s.settings.LyricsOnly == before.LyricsOnly && s.settings.ByArtist == before.ByArtist && s.settings.Language == before.Language {
		return
	}
	current := s.Confirm()
	if s.selected == 0 {
		current = nil // whoever is at the top stays at the top
	}
	s.filter()
	s.selected, s.scrollOffset, s.exportFocused = 0, 0, false
	if current != nil {
		s.selected = max(slices.IndexFunc(s.items, func(m song.SongMetadata) bool { return m.FilePath == current.FilePath }), 0)
		s.ensureSelectedVisible()
	}
}

// buildSongLabel builds a song's display text. It has only title and artist: tempo and key do not
// help to choose what to sing. Any white space becomes a single space, including line breaks that
// some score exporters leave in the composer credits, because a multi-line artist would run over
// the neighboring rows of the list.
func buildSongLabel(item song.SongMetadata) string {
	label := item.Title
	if item.Artist != "" {
		label += " · " + item.Artist
	}
	return strings.Join(strings.Fields(label), " ")
}

// truncateToWidth shortens s, keeping the start, which is the most recognizable part of a title,
// until it fits in maxWidth, adding "…" when it has to cut.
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

// tailToWidth cuts the start of s until it fits in maxWidth: when typing, the end is what matters.
func tailToWidth(s string, face *text.GoTextFace, maxWidth float64) string {
	r := []rune(s)
	for len(r) > 1 && text.Advance(string(r), face) > maxWidth {
		r = r[1:]
	}
	return string(r)
}

// MoveSelection moves the selected item by delta (positive goes down, negative goes up), wrapping
// around at the ends of the list and scrolling the visible window (scrollOffset) to keep the
// selection in view. It does nothing if the list is empty.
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

// Confirm returns the currently selected song, or nil if the list is empty.
func (s *SelectScreen) Confirm() *song.SongMetadata {
	if len(s.items) == 0 {
		return nil
	}
	item := s.items[s.selected]
	return &item
}

// Settings returns the current choices.
func (s *SelectScreen) Settings() Settings { return s.settings }

// changeOption changes the option with the given label and describes the new value (e.g. "Key +2").
func (s *SelectScreen) changeOption(label string, step int) string {
	for _, opt := range options {
		if opt.label == label {
			opt.change(&s.settings, step)
			return i18n.T(label) + " " + opt.value(s.settings)
		}
	}
	return ""
}

// navKey is a navigation command, common to the keyboard and to remotes.
type navKey int

const (
	navUp navKey = iota
	navDown
	navLeft
	navRight
	navConfirm
	navBack
	navPrevious // only in the menu: back to the previous value
)

// action is what the person asked to do with the selected song.
type action int

const (
	actionNone action = iota
	actionPlay
	actionExport
	actionQueue // open the phones' queue
	actionMenu  // open the settings
)

// confirm returns the action of what is focused in the list.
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

// Navigate applies a navigation command and returns the action it asked for, if any.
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

// press triggers a top button.
func (s *SelectScreen) press(b topButton) action {
	if b == topMenu {
		return actionMenu
	}
	s.toggleView()
	return actionNone
}

// HitTest turns a mouse position (x, y) into the index (absolute, in s.items) of the list row under
// the cursor, or -1 if there is no visible row there.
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

// PointAt updates the selection from the mouse at (x, y) and returns the action the click asked
// for, if any. Just moving the mouse selects the row, but a still mouse leaves the selection alone:
// otherwise it would undo, on every frame, what the person chose with the arrows.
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
		return actionNone // while dragging the bar, the mouse may pass over the list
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

// toggleView switches between viewing by song and by artist.
func (s *SelectScreen) toggleView() {
	s.change(func(settings *Settings) { settings.ByArtist = !settings.ByArtist })
}

// Update reads the keyboard and mouse and returns what to do with the selected song (see Confirm).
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

// drawTop draws the top buttons and, next to the settings, the key and speed if they are not the
// song's own: if forgotten, they would surprise the next singer.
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
			drawTextAt(screen, i18n.T("Settings"), s.fonts.Header, col, float64(x+w/2), middle, text.AlignCenter, text.AlignCenter)
			continue
		}
		drawTextAt(screen, i18n.T("View by:"), s.fonts.Small, ColorProgressText, float64(x)+optionPadding, middle, text.AlignStart, text.AlignCenter)
		drawTextAt(screen, either(s.settings.ByArtist, i18n.T("Artist"), i18n.T("Song")), s.fonts.Header, col, float64(x+w)-optionPadding, middle, text.AlignEnd, text.AlignCenter)
	}
	var changed []string
	if s.settings.Transpose != 0 {
		changed = append(changed, i18n.Sprintf("Key %+d", s.settings.Transpose))
	}
	if s.settings.Speed != 100 {
		changed = append(changed, i18n.Sprintf("Speed %d%%", s.settings.Speed))
	}
	x, y, _, h := topBox(topMenu)
	drawTextAt(screen, strings.Join(changed, "   "), s.fonts.Header, ColorCurrent, float64(x)-20, float64(y)+float64(h)/2, text.AlignEnd, text.AlignCenter)
}

func songCount(n int) string {
	if n == 1 {
		return i18n.T("1 song")
	}
	return i18n.Sprintf("%d songs", n)
}

func (s *SelectScreen) drawList(screen *ebiten.Image) {
	if len(s.items) == 0 {
		msg := i18n.T("No songs found.")
		if s.settings.LyricsOnly {
			msg = i18n.T("No songs with lyrics found. To see the others, change Songs in the Settings.")
		}
		drawTextAt(screen, msg, s.fonts.Preview, ColorUpcoming, sidePadding, selectListStartY, text.AlignStart, text.AlignStart)
		return
	}

	end := min(s.scrollOffset+visibleRows, len(s.items))
	for i := s.scrollOffset; i < end; i++ {
		y := selectListStartY + (i-s.scrollOffset)*rowHeight

		// The color alone marks the selected row, without a "> " text prefix, which looks like a
		// terminal and weighs the list down.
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
				drawTextAt(screen, i18n.Sprintf("Record %d", best), s.fonts.Small, ColorGood, exportX-20, float64(y)+(rowHeight-4)/2, text.AlignEnd, text.AlignCenter)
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
	drawTextAt(screen, i18n.T("Export MP3"), s.fonts.Small, col, exportX+exportW/2, float64(y)+h/2, text.AlignCenter, text.AlignCenter)
}

func (s *SelectScreen) drawFooter(screen *ebiten.Image) {
	hint := i18n.T("Type to search   Tab song or artist   ↑ ↓ move   Enter play   → export   F1 settings")
	if s.settings.Party {
		hint += i18n.T("   Esc phone queue")
	}
	if s.query != "" {
		hint = i18n.T("Esc clear the search   ↑ ↓ move   Enter play   → export")
	}
	if s.exportFocused {
		hint = i18n.T("Enter export the song as MP3   ← back")
	}
	if s.focused != topNone {
		hint = i18n.T("← → choose   Enter open   ↓ back to the songs")
		if s.focused == topView {
			hint = i18n.T("← → choose   Enter change   ↓ back to the songs")
		}
	}
	drawTextAt(screen, hint, s.fonts.Small, ColorProgressText, sidePadding, selectListBottom+16, text.AlignStart, text.AlignStart)
}
