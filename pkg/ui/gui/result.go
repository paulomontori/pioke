package gui

import (
	"fmt"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"pioke/pkg/i18n"
	"pioke/pkg/party"
	"pioke/pkg/scoring"
)

const (
	resultScoreY     = 190
	resultHeadlineY  = 295
	resultBarsY      = 345
	resultBarStep    = 44
	resultBarX       = 480
	resultBarW       = 400
	resultPassagesY  = 510
	resultPassageGap = 62
)

var (
	ColorGood = color.RGBA{R: 90, G: 210, B: 130, A: 255}
	ColorWeak = color.RGBA{R: 240, G: 140, B: 90, A: 255}
)

// ResultScreen shows the singer's score, at the end of the song, or the result of an export.
type ResultScreen struct {
	fonts  *Fonts
	title  string
	result scoring.Result

	best, worst  scoring.Passage
	showPassages bool

	partial string // how far the score of an interrupted song goes

	record string // the song's record, or that it was beaten

	message, messageHint string // in place of the score, when there is none

	audience party.Audience // the audience's score, which can arrive with the result already on screen
}

func NewResultScreen(fonts *Fonts, title string) *ResultScreen {
	return &ResultScreen{fonts: fonts, title: title}
}

// SetResult sets the rating to show.
func (r *ResultScreen) SetResult(result scoring.Result) {
	r.result = result
	r.best, r.worst, r.showPassages = result.BestAndWorst()
	r.SetMessage(problemMessage(result.Verdict()))
}

// SetPartial says that the song was interrupted at stoppedAtMS; 0 means it played to the end.
func (r *ResultScreen) SetPartial(stoppedAtMS, totalMS int64) {
	r.partial = ""
	if stoppedAtMS > 0 {
		r.partial = i18n.Sprintf("Partial score: up to %s of %s", formatMS(stoppedAtMS), formatMS(totalMS))
	}
}

// SetRecord compares the score with the previous record (hadPrevious tells whether there was one).
func (r *ResultScreen) SetRecord(isRecord, hadPrevious bool, previous int) {
	switch {
	case isRecord && hadPrevious:
		r.record = i18n.Sprintf("New record! The previous one was %d.", previous)
	case isRecord:
		r.record = i18n.T("Your first record for this song!")
	default:
		r.record = i18n.Sprintf("Your record: %d", previous)
	}
}

// SetMessage shows a message in place of the score.
func (r *ResultScreen) SetMessage(title, hint string) {
	r.message, r.messageHint = title, hint
}

// drawAudience shows the audience's score around x.
func (r *ResultScreen) drawAudience(screen *ebiten.Image, x float64) {
	score, label := "–", i18n.T("Vote from your phone!")
	switch r.audience.Votes {
	case 0:
	case 1:
		label = i18n.T("Audience: 1 vote")
	default:
		label = i18n.Sprintf("Audience: %d votes", r.audience.Votes)
	}
	if r.audience.Votes > 0 {
		score = fmt.Sprintf("%.0f", r.audience.Score)
	}
	drawTextAt(screen, score, r.fonts.Countdown, ColorProgressFill, x, resultScoreY, text.AlignCenter, text.AlignCenter)
	drawTextAt(screen, label, r.fonts.Header, ColorHeader, x, resultScoreY+62, text.AlignCenter, text.AlignCenter)
}

// hasAudience tells whether there are votes or people who can vote.
func (r *ResultScreen) hasAudience() bool { return r.audience.Votes+r.audience.Present > 0 }

// headline sums up the score in a sentence.
func headline(score float64) string {
	switch {
	case score >= 90:
		return i18n.T("Wow! You rocked it!")
	case score >= 70:
		return i18n.T("Really well done!")
	case score >= 50:
		return i18n.T("Nice! You can go even further.")
	default:
		return i18n.T("Good try! Sing it again and you'll do better.")
	}
}

// problemMessage explains why there is no score to show, or returns "" when there is.
func problemMessage(v scoring.Verdict) (title, hint string) {
	switch v {
	case scoring.VerdictNoMelody:
		return i18n.T("No score this time"), i18n.T("This song's melody is not in the file to compare with.")
	case scoring.VerdictNoVoice:
		return i18n.T("I didn't hear your voice"), i18n.T("Check that the right microphone is on.")
	case scoring.VerdictSpeakerOnly:
		return i18n.T("I only heard the speakers"), i18n.T("Sing closer to the microphone or use headphones.")
	default:
		return "", ""
	}
}

func (r *ResultScreen) Draw(screen *ebiten.Image) {
	screen.Fill(ColorBackground)
	const center = float64(screenWidth) / 2
	centered := func(s string, face *text.GoTextFace, col color.Color, y float64) {
		drawTextAt(screen, truncateToWidth(s, face, lyricAreaMaxWidth), face, col, center, y, text.AlignCenter, text.AlignCenter)
	}

	centered(r.title, r.fonts.Preview, ColorHeader, 70)
	centered(i18n.T("Enter or click: choose another song"), r.fonts.Small, ColorProgressText, 690)

	if r.message != "" {
		if r.hasAudience() {
			r.drawAudience(screen, center)
		}
		centered(r.message, r.fonts.Line, ColorCurrent, 310)
		centered(r.messageHint, r.fonts.Preview, ColorHeader, 380)
		return
	}

	centered(r.partial+r.record, r.fonts.Header, ColorProgressText, 106) // a partial score does not count for the record
	x := center
	if r.hasAudience() {
		const apart = 170
		x -= apart
		drawTextAt(screen, "PioKe", r.fonts.Header, ColorHeader, x, resultScoreY+62, text.AlignCenter, text.AlignCenter)
		r.drawAudience(screen, center+apart)
	}
	drawTextAt(screen, fmt.Sprintf("%.0f", r.result.FinalScore), r.fonts.Countdown, ColorCurrent, x, resultScoreY, text.AlignCenter, text.AlignCenter)
	centered(headline(r.result.FinalScore), r.fonts.Preview, ColorSung, resultHeadlineY)

	for i, bar := range []struct {
		label string
		score float64
	}{
		{i18n.T("Pitch"), r.result.PitchScore},
		{i18n.T("Rhythm"), r.result.RhythmScore},
		{i18n.T("Notes sung"), r.result.CoverageScore},
	} {
		y := float64(resultBarsY + i*resultBarStep)
		drawTextAt(screen, bar.label, r.fonts.Header, ColorHeader, resultBarX-20, y, text.AlignEnd, text.AlignCenter)
		vector.FillRect(screen, resultBarX, float32(y)-6, resultBarW, 12, ColorProgressTrack, false)
		vector.FillRect(screen, resultBarX, float32(y)-6, float32(resultBarW*bar.score/100), 12, ColorProgressFill, false)
		drawTextAt(screen, fmt.Sprintf("%.0f", bar.score), r.fonts.Header, ColorSung, resultBarX+resultBarW+20, y, text.AlignStart, text.AlignCenter)
	}

	if r.showPassages {
		r.drawPassage(screen, i18n.T("Best part"), r.best, ColorGood, resultPassagesY)
		r.drawPassage(screen, i18n.T("To improve"), r.worst, ColorWeak, resultPassagesY+resultPassageGap)
	}
}

func (r *ResultScreen) drawPassage(screen *ebiten.Image, label string, p scoring.Passage, col color.Color, y float64) {
	lyric := p.Lyric
	if lyric == "" {
		lyric = i18n.Sprintf("at %s", formatMS(p.StartMS))
	}
	drawTextAt(screen, fmt.Sprintf("%s (%.0f)", label, p.Score), r.fonts.Header, col, resultBarX-20, y, text.AlignEnd, text.AlignCenter)
	drawTextAt(screen, truncateToWidth(lyric, r.fonts.Preview, screenWidth-sidePadding-resultBarX), r.fonts.Preview, ColorSung, resultBarX, y, text.AlignStart, text.AlignCenter)
}
