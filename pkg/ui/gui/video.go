package gui

import (
	"image"
	"image/draw"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"pioke/pkg/party"
)

const (
	videoPlays = 2 // quantas vezes seguidas um vídeo passa

	// Durante a música, à esquerda, acima da letra; fora dela, grande.
	songVideoX, songVideoY, songVideoW, songVideoH = sidePadding, 84, 330, 200
	bigVideoX, bigVideoY, bigVideoW, bigVideoH     = 300, 130, 600, 440
)

// videoWall mostra na tela os vídeos da plateia, um de cada vez.
type videoWall struct {
	video *party.Video // nil sem nenhum
	ticks int
	shown int // quadro que está em image, ou -1
	image *ebiten.Image
}

// update passa o tempo do vídeo e, sem nenhum, pede o próximo.
func (v *videoWall) update(next func() (party.Video, bool)) {
	if v.video != nil {
		v.ticks++
		if v.frame() < len(v.video.Frames)*videoPlays {
			return
		}
		v.skip()
	}
	if video, ok := next(); ok && len(video.Frames) > 0 {
		v.video, v.ticks, v.shown = &video, 0, -1
	}
}

// frame é quantos quadros já passaram, contando as repetições.
func (v *videoWall) frame() int { return v.ticks * v.video.FPS / ebiten.DefaultTPS }

// skip tira o vídeo da tela.
func (v *videoWall) skip() {
	if v.image != nil {
		v.image.Deallocate()
	}
	v.video, v.image = nil, nil
}

func (v *videoWall) draw(screen *ebiten.Image, fonts *Fonts, big bool) {
	if v.video == nil {
		return
	}
	if i := v.frame() % len(v.video.Frames); i != v.shown {
		photo := v.video.Frames[i]
		pixels := image.NewRGBA(image.Rectangle{Max: photo.Bounds().Size()})
		draw.Draw(pixels, pixels.Rect, photo, photo.Bounds().Min, draw.Src)
		if v.image == nil {
			v.image = ebiten.NewImage(pixels.Rect.Dx(), pixels.Rect.Dy())
		}
		v.image.WritePixels(pixels.Pix)
		v.shown = i
	}
	x, y, w, h := float64(songVideoX), float64(songVideoY), float64(songVideoW), float64(songVideoH)
	if big {
		x, y, w, h = bigVideoX, bigVideoY, bigVideoW, bigVideoH
	}
	size := v.image.Bounds()
	scale := min(w/float64(size.Dx()), h/float64(size.Dy()))
	width, height := scale*float64(size.Dx()), scale*float64(size.Dy())
	if big {
		x += (w - width) / 2
	}
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleAlpha(min(1, float32(v.ticks)/12))
	screen.DrawImage(v.image, op)
	if big {
		drawTextAt(screen, v.video.From, fonts.Preview, ColorSung, x+width/2, y+height+22, text.AlignCenter, text.AlignCenter)
	} else { // ao lado, porque embaixo está a letra
		drawTextAt(screen, v.video.From, fonts.Header, ColorSung, x+width+12, y+height, text.AlignStart, text.AlignEnd)
	}
}
