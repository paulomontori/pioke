package gui

import (
	"fmt"
	"image/color"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"pioke/pkg/i18n"
	"pioke/pkg/model"
	"pioke/pkg/scoring"
	"pioke/pkg/ui/lyrics"
)

const (
	screenWidth  = 1280
	screenHeight = 720

	lyricAreaMaxWidth = screenWidth - 2*sidePadding
	sidePadding       = 60

	currentLineY = 320
	previewLineY = 400
	pausedLabelY = 200
	chordBadgeX  = qrX - chordBadgeW - 20
	chordBadgeY  = 20
	chordBadgeW  = 200
	chordBadgeH  = 60
	progressBarX = sidePadding
	progressBarY = 660
	progressBarW = screenWidth - 2*sidePadding
	progressBarH = 10
)

var (
	ColorOptionBG      = color.RGBA{R: 34, G: 34, B: 48, A: 255}
	ColorMenuShade     = color.RGBA{A: 170}
	ColorBackground    = color.RGBA{R: 20, G: 20, B: 30, A: 255}
	ColorHeader        = color.RGBA{R: 150, G: 150, B: 170, A: 255}
	ColorSung          = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	ColorCurrent       = color.RGBA{R: 255, G: 215, B: 0, A: 255}
	ColorUpcoming      = color.RGBA{R: 100, G: 100, B: 115, A: 255}
	ColorChordBadgeBG  = color.RGBA{R: 90, G: 60, B: 160, A: 255}
	ColorChordText     = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	ColorProgressTrack = color.RGBA{R: 60, G: 60, B: 70, A: 255}
	ColorProgressFill  = color.RGBA{R: 0, G: 200, B: 200, A: 255}
	ColorProgressText  = color.RGBA{R: 180, G: 180, B: 190, A: 255}
)

// View draws the live playback screen: the current line highlighted (with progress by
// syllable/word), a preview of the next line, the chord badge and the progress bar. It caches the
// spans and the line breaks per song, because they do not depend on the playback time: only the
// current position within them changes on each frame.
type View struct {
	fonts *Fonts

	cachedSong *model.Karaoke
	spans      []lyrics.Span
	lines      [][]lyrics.Span
	lane       noteLane
}

func NewView() *View {
	return &View{fonts: NewFonts()}
}

func (v *View) Render(screen *ebiten.Image, song *model.Karaoke, posMS int64, paused bool, countdown int) {
	screen.Fill(ColorBackground)

	if song == nil {
		v.drawCentered(screen, i18n.T("Waiting for a song..."), v.fonts.Line, ColorHeader, screenHeight/2)
		return
	}

	v.ensureCache(song)

	v.drawHeader(screen, song)
	v.drawChordBadge(screen, song.ChordAt(posMS))
	v.drawLyrics(screen, posMS)
	v.drawProgressBar(screen, song, posMS)
	v.drawControls(screen, paused, countdown)
}

// drawControls shows the commands in the footer and, above the lyrics, the pause notice or the
// countdown to resume.
func (v *View) drawControls(screen *ebiten.Image, paused bool, countdown int) {
	switch {
	case countdown > 0:
		v.drawCentered(screen, strconv.Itoa(countdown), v.fonts.Countdown, ColorCurrent, pausedLabelY)
	case paused:
		v.drawCentered(screen, i18n.T("PAUSED"), v.fonts.Chord, ColorCurrent, pausedLabelY)
	}
	boxes := controlBoxes(v.fonts, paused, countdown)
	mx, my := ebiten.CursorPosition()
	drawControlBoxes(screen, v.fonts, boxes, controlAt(boxes, mx, my))
}

// ensureCache recomputes spans/lines when the song has changed since the last Render. They do not
// depend on posMS, only on the content of the song and on the width available on screen (fixed
// here).
func (v *View) ensureCache(song *model.Karaoke) {
	if song == v.cachedSong {
		return
	}
	v.cachedSong = song
	v.spans = lyrics.Spans(song)
	v.lines = lyrics.Wrap(v.spans, lyricAreaMaxWidth, func(s string) float64 {
		return text.Advance(s, v.fonts.Line)
	})
	v.lane = newNoteLane(scoring.ExtractReferenceNotes(song))
}

func (v *View) drawHeader(screen *ebiten.Image, song *model.Karaoke) {
	header := song.Title
	if song.Artist != "" {
		header += " - " + song.Artist
	}
	if bpm := song.BPM(); bpm > 0 {
		header += fmt.Sprintf("  |  BPM: %d", bpm)
	}
	if song.Key != "" {
		header += i18n.T("  |  Key: ") + song.Key
	}
	v.drawText(screen, truncateToWidth(header, v.fonts.Header, chordBadgeX-sidePadding-20), v.fonts.Header, ColorHeader, sidePadding, 20, text.AlignStart)
}

func (v *View) drawChordBadge(screen *ebiten.Image, chord string) {
	if chord == "" {
		return
	}

	vector.FillRect(screen, chordBadgeX, chordBadgeY, chordBadgeW, chordBadgeH, ColorChordBadgeBG, true)
	cx := float64(chordBadgeX) + float64(chordBadgeW)/2
	cy := float64(chordBadgeY) + float64(chordBadgeH)/2
	v.drawTextAligned(screen, chord, v.fonts.Chord, ColorChordText, cx, cy, text.AlignCenter, text.AlignCenter)
}

func (v *View) drawLyrics(screen *ebiten.Image, posMS int64) {
	if len(v.spans) == 0 {
		v.drawCentered(screen, i18n.T("(no lyrics)"), v.fonts.Line, ColorUpcoming, currentLineY)
		return
	}

	activeIdx := lyrics.Active(v.spans, posMS)
	lineIdx := lyrics.LineOf(v.lines, activeIdx)
	lineStart := v.lineStartSpanIndex(lineIdx)

	v.drawLine(screen, v.lines[lineIdx], lineStart, activeIdx, currentLineY)

	if lineIdx+1 < len(v.lines) {
		preview := lyrics.Text(v.lines[lineIdx+1])
		v.drawCentered(screen, preview, v.fonts.Preview, ColorUpcoming, previewLineY)
	}
}

// drawLine draws the spans of a line side by side, centered horizontally, colored according to
// whether they were already sung (global index < activeIdx), are playing now (== activeIdx) or have
// not come yet (> activeIdx).
func (v *View) drawLine(screen *ebiten.Image, line []lyrics.Span, lineStart, activeIdx int, y float64) {
	full := lyrics.Text(line)
	totalWidth := text.Advance(full, v.fonts.Line)
	x := (float64(screenWidth) - totalWidth) / 2

	for i, sp := range line {
		globalIdx := lineStart + i
		col := ColorUpcoming
		switch {
		case globalIdx == activeIdx:
			col = ColorCurrent
		case globalIdx < activeIdx:
			col = ColorSung
		}

		v.drawTextAligned(screen, sp.Text, v.fonts.Line, col, x, y, text.AlignStart, text.AlignCenter)
		x += text.Advance(sp.Text, v.fonts.Line)
	}
}

func (v *View) lineStartSpanIndex(lineIdx int) int {
	start := 0
	for i := range lineIdx {
		start += len(v.lines[i])
	}
	return start
}

func (v *View) drawProgressBar(screen *ebiten.Image, song *model.Karaoke, posMS int64) {
	totalMS := song.DurationMS

	vector.FillRect(screen, progressBarX, progressBarY, progressBarW, progressBarH, ColorProgressTrack, false)
	if totalMS > 0 {
		frac := float64(posMS) / float64(totalMS)
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		vector.FillRect(screen, progressBarX, progressBarY, float32(float64(progressBarW)*frac), progressBarH, ColorProgressFill, false)
	}

	label := fmt.Sprintf("%s / %s", formatMS(posMS), formatMS(totalMS))
	v.drawText(screen, label, v.fonts.Small, ColorProgressText, sidePadding, progressBarY+18, text.AlignStart)
}

func (v *View) drawCentered(screen *ebiten.Image, s string, face *text.GoTextFace, col color.Color, y float64) {
	drawTextAt(screen, s, face, col, float64(screenWidth)/2, y, text.AlignCenter, text.AlignCenter)
}

func (v *View) drawText(screen *ebiten.Image, s string, face *text.GoTextFace, col color.Color, x, y float64, primaryAlign text.Align) {
	drawTextAt(screen, s, face, col, x, y, primaryAlign, text.AlignStart)
}

func (v *View) drawTextAligned(screen *ebiten.Image, s string, face *text.GoTextFace, col color.Color, x, y float64, primaryAlign, secondaryAlign text.Align) {
	drawTextAt(screen, s, face, col, x, y, primaryAlign, secondaryAlign)
}

// drawTextAt draws s with a face/color/alignment at a position (x, y). It is a free function
// instead of a method so that any screen of the package can use it.
func drawTextAt(screen *ebiten.Image, s string, face *text.GoTextFace, col color.Color, x, y float64, primaryAlign, secondaryAlign text.Align) {
	op := &text.DrawOptions{}
	op.GeoM.Translate(x, y)
	op.LineSpacing = face.Size * 1.2
	op.PrimaryAlign = primaryAlign
	op.SecondaryAlign = secondaryAlign
	op.ColorScale.ScaleWithColor(col)
	text.Draw(screen, s, face, op)
}

func formatMS(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	totalSeconds := ms / 1000
	return fmt.Sprintf("%02d:%02d", totalSeconds/60, totalSeconds%60)
}
