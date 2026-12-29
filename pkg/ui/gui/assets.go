package gui

import (
	"bytes"
	_ "embed"
	"image/png"

	"github.com/hajimehoshi/ebiten/v2"
)

//go:embed assets/logo.png
var logoPNG []byte

// logoImage is the PioKe logo, built into the binary instead of read from a relative path on disk:
// the project aims to be a single, light binary that runs the same wherever it is copied to
// (Raspberry Pi, Smart TV, etc.).
var logoImage = loadLogo()

func loadLogo() *ebiten.Image {
	img, err := png.Decode(bytes.NewReader(logoPNG))
	if err != nil {
		panic(err)
	}
	return ebiten.NewImageFromImage(img)
}
