package scoring

import (
	"fmt"
	"strings"
)

// OctaveErrorMode controla como um erro de oitava (cantar a mesma nota uma ou mais oitavas acima
// ou abaixo do alvo) é tratado na pontuação de afinação de uma nota.
type OctaveErrorMode int

const (
	// OctaveIgnore corrige o erro de oitava antes de pontuar e não aplica nenhuma penalidade —
	// cantar na oitava errada conta como acerto.
	OctaveIgnore OctaveErrorMode = iota
	// OctavePenalize corrige o erro de oitava antes de pontuar, mas aplica OctavePenaltyFactor à
	// pontuação da nota quando a correção foi necessária.
	OctavePenalize
	// OctaveStrict não corrige oitava: a nota é pontuada com o desvio em cents bruto, então
	// cantar na oitava errada normalmente zera a pontuação daquela nota.
	OctaveStrict
)

// ScoringPreset agrupa os parâmetros de um nível de dificuldade — nenhuma regra de pontuação é
// fixa no código; tudo que varia por nível vive aqui, e a função de score final recebe o preset
// escolhido como parâmetro.
type ScoringPreset struct {
	Name string

	// CentsFullScoreAbs: desvio de afinação (valor absoluto, em cents) até o qual a nota recebe
	// pontuação de afinação máxima (100).
	CentsFullScoreAbs float64
	// CentsZeroScoreAbs: desvio de afinação (valor absoluto, em cents) a partir do qual a nota
	// recebe pontuação de afinação zero. Entre CentsFullScoreAbs e CentsZeroScoreAbs a pontuação
	// cai linearmente.
	CentsZeroScoreAbs float64

	// TimeToleranceMS: desvio do onset detectado em relação ao start_ms da nota de referência a
	// partir do qual a pontuação de ritmo daquela nota chega a zero (cai linearmente até lá).
	TimeToleranceMS int64

	// PitchFloor e RhythmFloor são o mínimo que uma nota cantada recebe em cada componente, por pior
	// que seja; Generosity (0 a 1) diz quanto a pontuação das notas razoáveis é puxada para cima. Ver
	// ease.
	PitchFloor  float64
	RhythmFloor float64
	Generosity  float64

	OctaveErrorMode OctaveErrorMode
	// OctavePenaltyFactor multiplica a pontuação de afinação da nota quando uma correção de
	// oitava foi aplicada (só usado com OctavePenalize).
	OctavePenaltyFactor float64

	// Pesos (0-100, somam 100) de cada componente na pontuação final da música.
	WeightPitch    float64
	WeightRhythm   float64
	WeightCoverage float64
}

// PresetEasy, PresetMedium e PresetHard são os níveis de dificuldade. O PioKe é uma brincadeira: cantar mal
// dá uma nota perto de 50, cantar razoavelmente bem passa de 80, e só quem não canta quase nada fica bem
// abaixo disso. Perto de 100, só cantando bem mesmo. Isso vale para o fácil; no médio e no difícil os mesmos
// erros custam cada vez mais (TestLevelsDiffer). TestSingersGetFairScores confere as faixas com cantores
// simulados.
//
//	                          easy         medium        hard
//	Cents p/ score máximo     ±40          ±25           ±15
//	Cents p/ score zero       ±220         ±160          ±120
//	Tolerância de tempo       ±500ms       ±300ms        ±200ms
//	Mínimo afinação/ritmo     18/20        6/8           0/0
//	Generosidade              0,6          0,35          0,15
//	Erro de oitava            ignorado em todos os níveis
//	Peso afinação/ritmo/cob.  70/15/15     70/15/15      80/10/10
//
// A oitava não conta como erro porque cada voz canta na sua: um homem normalmente canta uma oitava abaixo
// da melodia escrita.
var (
	PresetEasy = ScoringPreset{
		Name:                "easy",
		CentsFullScoreAbs:   40,
		CentsZeroScoreAbs:   220,
		TimeToleranceMS:     500,
		PitchFloor:          18,
		RhythmFloor:         20,
		Generosity:          0.6,
		OctaveErrorMode:     OctaveIgnore,
		OctavePenaltyFactor: 1.0,
		WeightPitch:         70,
		WeightRhythm:        15,
		WeightCoverage:      15,
	}

	PresetMedium = ScoringPreset{
		Name:                "medium",
		CentsFullScoreAbs:   25,
		CentsZeroScoreAbs:   160,
		TimeToleranceMS:     300,
		PitchFloor:          6,
		RhythmFloor:         8,
		Generosity:          0.35,
		OctaveErrorMode:     OctaveIgnore,
		OctavePenaltyFactor: 1.0,
		WeightPitch:         70,
		WeightRhythm:        15,
		WeightCoverage:      15,
	}

	PresetHard = ScoringPreset{
		Name:                "hard",
		CentsFullScoreAbs:   15,
		CentsZeroScoreAbs:   120,
		TimeToleranceMS:     200,
		PitchFloor:          0,
		RhythmFloor:         0,
		Generosity:          0.15,
		OctaveErrorMode:     OctaveIgnore,
		OctavePenaltyFactor: 1.0,
		WeightPitch:         80,
		WeightRhythm:        10,
		WeightCoverage:      10,
	}
)

// InTuneCents é o desvio até o qual a voz aparece como afinada enquanto se canta: o que ainda vale 70% da
// afinação neste nível.
func (p ScoringPreset) InTuneCents() float64 {
	return p.CentsFullScoreAbs + 0.3*(p.CentsZeroScoreAbs-p.CentsFullScoreAbs)
}

// PresetByName resolve "easy", "medium" ou "hard" (case-insensitive) para o ScoringPreset
// correspondente.
func PresetByName(name string) (ScoringPreset, error) {
	switch strings.ToLower(name) {
	case "easy":
		return PresetEasy, nil
	case "medium":
		return PresetMedium, nil
	case "hard":
		return PresetHard, nil
	default:
		return ScoringPreset{}, fmt.Errorf("nível de dificuldade desconhecido: %q (use easy, medium ou hard)", name)
	}
}
