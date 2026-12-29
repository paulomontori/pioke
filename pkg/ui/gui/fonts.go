package gui

import (
	"bytes"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"golang.org/x/image/font/gofont/goregular"
)

// Fonts groups the scalable text faces used by the playback screen, in fixed sizes meant for
// reading from a distance (karaoke, possibly on a TV).
type Fonts struct {
	Header    *text.GoTextFace // title/artist
	Line      *text.GoTextFace // current line, being sung
	Preview   *text.GoTextFace // preview of the next line
	Chord     *text.GoTextFace // chord badge
	Countdown *text.GoTextFace // countdown to resume from a pause
	Small     *text.GoTextFace // footer, progress bar
}

// NewFonts loads the Go Regular font (shipped in golang.org/x/image, with no external file) once
// and builds the faces in each size used on screen.
func NewFonts() *Fonts {
	source, err := text.NewGoTextFaceSource(bytes.NewReader(goregular.TTF))
	if err != nil {
		// goregular.TTF is an embedded constant: it would only fail if the Go binary itself were
		// corrupted, never because of something at run time.
		panic(err)
	}

	face := func(size float64) *text.GoTextFace {
		return &text.GoTextFace{Source: source, Size: size}
	}

	return &Fonts{
		Header:    face(20),
		Line:      face(48),
		Preview:   face(26),
		Chord:     face(40),
		Countdown: face(120),
		Small:     face(16),
	}
}
