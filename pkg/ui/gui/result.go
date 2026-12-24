package gui

import (
	"fmt"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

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

// ResultScreen mostra a nota de quem cantou, no fim da música, ou o resultado de uma exportação.
type ResultScreen struct {
	fonts  *Fonts
	title  string
	result scoring.Result

	best, worst  scoring.Passage
	showPassages bool

	partial string // até onde vale a nota de uma música interrompida

	record string // o recorde da música, ou que ele foi batido

	message, messageHint string // no lugar da nota, quando não há uma

	audience party.Audience // a nota do público, que pode chegar com o resultado já na tela
}

func NewResultScreen(fonts *Fonts, title string) *ResultScreen {
	return &ResultScreen{fonts: fonts, title: title}
}

// SetResult define a avaliação a mostrar.
func (r *ResultScreen) SetResult(result scoring.Result) {
	r.result = result
	r.best, r.worst, r.showPassages = result.BestAndWorst()
	r.SetMessage(problemMessage(result.Verdict()))
}

// SetPartial avisa que a música foi interrompida em stoppedAtMS; 0 significa que tocou até o fim.
func (r *ResultScreen) SetPartial(stoppedAtMS, totalMS int64) {
	r.partial = ""
	if stoppedAtMS > 0 {
		r.partial = "Nota parcial: até " + formatMS(stoppedAtMS) + " de " + formatMS(totalMS)
	}
}

// SetRecord compara a nota com o recorde anterior (hadPrevious diz se havia um).
func (r *ResultScreen) SetRecord(isRecord, hadPrevious bool, previous int) {
	switch {
	case isRecord && hadPrevious:
		r.record = fmt.Sprintf("Novo recorde! O anterior era %d.", previous)
	case isRecord:
		r.record = "Seu primeiro recorde nesta música!"
	default:
		r.record = fmt.Sprintf("Seu recorde: %d", previous)
	}
}

// SetMessage mostra uma mensagem no lugar da nota.
func (r *ResultScreen) SetMessage(title, hint string) {
	r.message, r.messageHint = title, hint
}

// drawAudience mostra a nota do público em torno de x.
func (r *ResultScreen) drawAudience(screen *ebiten.Image, x float64) {
	score, label := "–", "Votem pelo celular!"
	switch r.audience.Votes {
	case 0:
	case 1:
		label = "Público: 1 voto"
	default:
		label = fmt.Sprintf("Público: %d votos", r.audience.Votes)
	}
	if r.audience.Votes > 0 {
		score = fmt.Sprintf("%.0f", r.audience.Score)
	}
	drawTextAt(screen, score, r.fonts.Countdown, ColorProgressFill, x, resultScoreY, text.AlignCenter, text.AlignCenter)
	drawTextAt(screen, label, r.fonts.Header, ColorHeader, x, resultScoreY+62, text.AlignCenter, text.AlignCenter)
}

// hasAudience informa se há votos ou quem possa votar.
func (r *ResultScreen) hasAudience() bool { return r.audience.Votes+r.audience.Present > 0 }

// headline resume a nota em uma frase.
func headline(score float64) string {
	switch {
	case score >= 90:
		return "Show! Você arrasou!"
	case score >= 70:
		return "Mandou muito bem!"
	case score >= 50:
		return "Boa! Dá para ir mais longe."
	default:
		return "Valeu! Tente de novo que melhora."
	}
}

// problemMessage explica por que não há nota para mostrar, ou retorna "" quando há.
func problemMessage(v scoring.Verdict) (title, hint string) {
	switch v {
	case scoring.VerdictNoMelody:
		return "Sem nota desta vez", "Esta música não tem a melodia cadastrada para comparar."
	case scoring.VerdictNoVoice:
		return "Não ouvi sua voz", "Confira se o microfone certo está ligado."
	case scoring.VerdictSpeakerOnly:
		return "Só ouvi a caixa de som", "Cante mais perto do microfone ou use fone de ouvido."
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
	centered("Enter ou clique: escolher outra música", r.fonts.Small, ColorProgressText, 690)

	if r.message != "" {
		if r.hasAudience() {
			r.drawAudience(screen, center)
		}
		centered(r.message, r.fonts.Line, ColorCurrent, 310)
		centered(r.messageHint, r.fonts.Preview, ColorHeader, 380)
		return
	}

	centered(r.partial+r.record, r.fonts.Header, ColorProgressText, 106) // uma nota parcial não conta para o recorde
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
		{"Afinação", r.result.PitchScore},
		{"Ritmo", r.result.RhythmScore},
		{"Notas cantadas", r.result.CoverageScore},
	} {
		y := float64(resultBarsY + i*resultBarStep)
		drawTextAt(screen, bar.label, r.fonts.Header, ColorHeader, resultBarX-20, y, text.AlignEnd, text.AlignCenter)
		vector.FillRect(screen, resultBarX, float32(y)-6, resultBarW, 12, ColorProgressTrack, false)
		vector.FillRect(screen, resultBarX, float32(y)-6, float32(resultBarW*bar.score/100), 12, ColorProgressFill, false)
		drawTextAt(screen, fmt.Sprintf("%.0f", bar.score), r.fonts.Header, ColorSung, resultBarX+resultBarW+20, y, text.AlignStart, text.AlignCenter)
	}

	if r.showPassages {
		r.drawPassage(screen, "Melhor trecho", r.best, ColorGood, resultPassagesY)
		r.drawPassage(screen, "Para melhorar", r.worst, ColorWeak, resultPassagesY+resultPassageGap)
	}
}

func (r *ResultScreen) drawPassage(screen *ebiten.Image, label string, p scoring.Passage, col color.Color, y float64) {
	lyric := p.Lyric
	if lyric == "" {
		lyric = "aos " + formatMS(p.StartMS)
	}
	drawTextAt(screen, fmt.Sprintf("%s (%.0f)", label, p.Score), r.fonts.Header, col, resultBarX-20, y, text.AlignEnd, text.AlignCenter)
	drawTextAt(screen, truncateToWidth(lyric, r.fonts.Preview, screenWidth-sidePadding-resultBarX), r.fonts.Preview, ColorSung, resultBarX, y, text.AlignStart, text.AlignCenter)
}
