// Package soundfont provides the instrument samples used by the realistic timbre.
//
// The built-in file, pioke.sf2, is a selection from Fluid R3 GM, by Frank Wen (MIT license, see
// LICENSE-FluidR3.txt): 29 instruments and a drum kit, in mono and at a reduced sample rate, to fit
// in the binary. Whoever wants more quality can point to another SoundFont with Use.
package soundfont

import (
	"bufio"
	"bytes"
	_ "embed"
	"io"
	"log"
	"os"
	"sync"

	"github.com/sinshu/go-meltysynth/meltysynth"

	"pioke/pkg/i18n"
)

//go:embed pioke.sf2
var embedded []byte

var loadEmbedded = sync.OnceValues(func() (*meltysynth.SoundFont, error) {
	return parse(bytes.NewReader(embedded))
})

var (
	mu     sync.Mutex
	custom *meltysynth.SoundFont
	local  string // file to load on first use; empty if there is none or it has already been read
)

// Use replaces the built-in samples with those of the given .sf2 file.
func Use(path string) error {
	sf, err := open(path)
	if err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	custom = sf
	return nil
}

// UseLazily is like Use, but only reads the file when the real timbre is played: a full SoundFont
// has hundreds of megabytes. If it can't be read, the built-in samples stay in use.
func UseLazily(path string) {
	mu.Lock()
	defer mu.Unlock()
	local = path
}

func open(path string) (*meltysynth.SoundFont, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, i18n.Errorf("error opening the SoundFont: %w", err)
	}
	defer f.Close()
	sf, err := parse(bufio.NewReaderSize(f, 1<<20))
	if err != nil {
		return nil, i18n.Errorf("%s is not a valid SoundFont (.sf2): %w", path, err)
	}
	return sf, nil
}

// parse reads a SoundFont. The library panics on some corrupted files, so that becomes an error
// too.
func parse(r io.Reader) (sf *meltysynth.SoundFont, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = i18n.Errorf("corrupted file: %v", p)
		}
	}()
	return meltysynth.NewSoundFont(r)
}

// Font returns the SoundFont in use. complete tells whether it has every General MIDI instrument (a
// user's file) or only the built-in selection, in which case the requested program must go through
// Closest.
func Font() (sf *meltysynth.SoundFont, complete bool, err error) {
	mu.Lock()
	defer mu.Unlock()
	if custom == nil && local != "" {
		if custom, err = open(local); err != nil {
			log.Printf(i18n.T("using the built-in instruments: %v"), err)
		}
		local = ""
	}
	if custom != nil {
		return custom, true, nil
	}
	sf, err = loadEmbedded()
	return sf, false, err
}

// Closest returns, among the instruments in the built-in file, the one most like program (0 to
// 127).
func Closest(program int) int {
	if program < 0 || program >= len(closest) {
		return 0
	}
	return closest[program]
}

// ClosestDrum returns, among the pieces of the built-in drum kit, the one most like key.
func ClosestDrum(key int) int {
	if c, ok := closestDrum[key]; ok {
		return c
	}
	return key
}

// closestDrum covers the pieces that the built-in file does not have; it goes from key 35 to 81.
var closestDrum = map[int]int{
	27: 76, 28: 39, 29: 73, 30: 73, 31: 37, 32: 37, 33: 37, 34: 56, // effects and metronome
	82: 70, 83: 54, 84: 81, 85: 75, 86: 43, 87: 41, // shaker, jingle bells, bells, castanets, surdos
}

// closest has one line per family of eight General MIDI instruments.
var closest = [128]int{
	0, 0, 0, 0, 4, 4, 0, 24, // pianos, harpsichord
	8, 8, 8, 11, 12, 12, 14, 24, // pitched percussion
	16, 16, 16, 16, 16, 21, 22, 21, // organs, accordion, harmonica
	24, 25, 27, 27, 27, 27, 27, 25, // acoustic and electric guitars
	32, 33, 33, 33, 33, 33, 33, 33, // basses
	40, 40, 42, 42, 48, 46, 46, 47, // strings
	48, 48, 48, 48, 53, 53, 53, 57, // ensembles and choir
	56, 57, 58, 56, 60, 57, 57, 57, // brass
	65, 65, 65, 65, 68, 68, 70, 71, // reeds
	73, 73, 73, 73, 73, 73, 73, 73, // flutes
	71, 40, 73, 71, 27, 53, 48, 33, // synthetic leads
	48, 48, 48, 53, 48, 48, 53, 48, // pads
	8, 48, 8, 24, 11, 48, 48, 24, // effects
	25, 25, 25, 24, 12, 21, 40, 68, // ethnic
	14, 12, 11, 12, 47, 47, 47, 14, // percussive
	24, 73, 48, 73, 14, 48, 48, 47, // sound effects
}
