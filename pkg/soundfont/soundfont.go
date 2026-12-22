// Package soundfont fornece as amostras de instrumentos usadas pelo timbre realista.
//
// O arquivo embutido, pioke.sf2, é uma seleção do Fluid R3 GM, de Frank Wen (licença MIT, ver
// LICENSE-FluidR3.txt): 29 instrumentos e uma bateria, em mono e com taxa de amostragem reduzida,
// para caber no binário. Quem quiser mais qualidade pode apontar para outro SoundFont com Use.
package soundfont

import (
	"bufio"
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"log"
	"os"
	"sync"

	"github.com/sinshu/go-meltysynth/meltysynth"
)

//go:embed pioke.sf2
var embedded []byte

var loadEmbedded = sync.OnceValues(func() (*meltysynth.SoundFont, error) {
	return parse(bytes.NewReader(embedded))
})

var (
	mu     sync.Mutex
	custom *meltysynth.SoundFont
	local  string // arquivo a carregar no primeiro uso; vazio se não há ou se já foi lido
)

// Use troca as amostras embutidas pelas do arquivo .sf2 informado.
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

// UseLazily é como Use, mas só lê o arquivo quando o timbre real for tocado: um SoundFont completo tem
// centenas de megabytes. Se ele não puder ser lido, as amostras embutidas continuam valendo.
func UseLazily(path string) {
	mu.Lock()
	defer mu.Unlock()
	local = path
}

func open(path string) (*meltysynth.SoundFont, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("erro ao abrir SoundFont: %w", err)
	}
	defer f.Close()
	sf, err := parse(bufio.NewReaderSize(f, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("%s não é um SoundFont (.sf2) válido: %w", path, err)
	}
	return sf, nil
}

// parse lê um SoundFont. A biblioteca entra em pânico com alguns arquivos corrompidos, então isso
// também vira erro.
func parse(r io.Reader) (sf *meltysynth.SoundFont, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("arquivo corrompido: %v", p)
		}
	}()
	return meltysynth.NewSoundFont(r)
}

// Font retorna o SoundFont em uso. complete diz se ele tem todos os instrumentos General MIDI (um
// arquivo do usuário) ou só a seleção embutida, caso em que o programa pedido deve passar por
// Closest.
func Font() (sf *meltysynth.SoundFont, complete bool, err error) {
	mu.Lock()
	defer mu.Unlock()
	if custom == nil && local != "" {
		if custom, err = open(local); err != nil {
			log.Printf("usando os instrumentos embutidos: %v", err)
		}
		local = ""
	}
	if custom != nil {
		return custom, true, nil
	}
	sf, err = loadEmbedded()
	return sf, false, err
}

// Closest retorna, entre os instrumentos do arquivo embutido, o mais parecido com program (0 a 127).
func Closest(program int) int {
	if program < 0 || program >= len(closest) {
		return 0
	}
	return closest[program]
}

// ClosestDrum retorna, entre as peças da bateria embutida, a mais parecida com key.
func ClosestDrum(key int) int {
	if c, ok := closestDrum[key]; ok {
		return c
	}
	return key
}

// closestDrum cobre as peças que o arquivo embutido não tem; ele vai da tecla 35 à 81.
var closestDrum = map[int]int{
	27: 76, 28: 39, 29: 73, 30: 73, 31: 37, 32: 37, 33: 37, 34: 56, // efeitos e metrônomo
	82: 70, 83: 54, 84: 81, 85: 75, 86: 43, 87: 41, // chocalho, guizos, sinos, castanholas, surdos
}

// closest tem uma linha por família de oito instrumentos General MIDI.
var closest = [128]int{
	0, 0, 0, 0, 4, 4, 0, 24, // pianos, cravo
	8, 8, 8, 11, 12, 12, 14, 24, // percussão com altura
	16, 16, 16, 16, 16, 21, 22, 21, // órgãos, sanfona, gaita
	24, 25, 27, 27, 27, 27, 27, 25, // violões e guitarras
	32, 33, 33, 33, 33, 33, 33, 33, // baixos
	40, 40, 42, 42, 48, 46, 46, 47, // cordas
	48, 48, 48, 48, 53, 53, 53, 57, // conjuntos e coro
	56, 57, 58, 56, 60, 57, 57, 57, // metais
	65, 65, 65, 65, 68, 68, 70, 71, // palhetas
	73, 73, 73, 73, 73, 73, 73, 73, // flautas
	71, 40, 73, 71, 27, 53, 48, 33, // solos sintéticos
	48, 48, 48, 53, 48, 48, 53, 48, // pads
	8, 48, 8, 24, 11, 48, 48, 24, // efeitos
	25, 25, 25, 24, 12, 21, 40, 68, // étnicos
	14, 12, 11, 12, 47, 47, 47, 14, // percussivos
	24, 73, 48, 73, 14, 48, 48, 47, // efeitos sonoros
}
