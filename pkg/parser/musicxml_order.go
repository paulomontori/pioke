package parser

import (
	"slices"
	"strconv"
	"strings"
)

// jumpMarks são as marcas de um compasso que mudam a ordem de execução.
type jumpMarks struct {
	repeatStart bool
	repeatEnd   bool
	repeatTimes int   // vezes que o trecho toca ao todo; 0 = padrão (2)
	ending      []int // passagens em que o compasso toca, se está numa casa de 1ª/2ª vez

	segno, coda, toCoda, fine bool
	daCapo, dalSegno          bool
}

// maxPlayedMeasures protege contra partituras com marcas contraditórias.
const maxPlayedMeasures = 5000

// playOrder retorna os índices dos compassos na ordem em que são tocados. No trecho refeito por um
// D.C. ou D.S. as repetições não são feitas de novo e só a última casa toca, como é a convenção; da
// Coda em diante a música volta ao normal. Cada D.C. ou D.S. é obedecido uma vez.
func playOrder(marks []jumpMarks) []int {
	var order []int
	repeatStart, pass := 0, 1
	replaying := false // entre um D.C./D.S. e a Coda ou o ponto de onde se saltou
	jumpedFrom := map[int]bool{}

	for i := 0; i < len(marks) && len(order) < maxPlayedMeasures; {
		m := marks[i]
		if m.repeatStart && i != repeatStart {
			repeatStart, pass = i, 1
		}

		lastPass := 0 // última passagem prevista pelas casas deste trecho; 0 = compasso fora de casa
		if m.ending != nil {
			lastPass = lastEndingPass(marks, i)
			wanted := pass
			if replaying {
				wanted = lastPass
			}
			if !slices.Contains(m.ending, wanted) {
				i++
				continue
			}
		}

		order = append(order, i)

		if replaying && m.toCoda {
			if coda := slices.IndexFunc(marks[i+1:], func(m jumpMarks) bool { return m.coda }); coda >= 0 {
				i += 1 + coda
				replaying = false
				repeatStart, pass = i, 1
				continue
			}
		}
		if len(jumpedFrom) > 0 && m.fine {
			break
		}

		if m.repeatEnd && !replaying {
			times := m.repeatTimes
			if times == 0 {
				times = 2
			}
			if pass < max(times, lastPass) {
				pass++
				i = repeatStart
				continue
			}
			repeatStart, pass = i+1, 1
		} else if m.ending != nil && slices.Contains(m.ending, lastPass) && (i+1 == len(marks) || marks[i+1].ending == nil) {
			// Fim da última casa: o que vem depois é outro trecho.
			repeatStart, pass = i+1, 1
		}

		if m.daCapo || m.dalSegno {
			if !jumpedFrom[i] {
				jumpedFrom[i] = true
				replaying = true
				i = 0
				if m.dalSegno {
					i = max(slices.IndexFunc(marks, func(m jumpMarks) bool { return m.segno }), 0)
				}
				continue
			}
			replaying = false
		}
		i++
	}
	return order
}

// lastEndingPass retorna a maior passagem citada no grupo de casas consecutivas que contém i.
func lastEndingPass(marks []jumpMarks, i int) int {
	last := 0
	for j := i; j >= 0 && marks[j].ending != nil; j-- {
		last = max(last, slices.Max(marks[j].ending))
	}
	for j := i; j < len(marks) && marks[j].ending != nil; j++ {
		last = max(last, slices.Max(marks[j].ending))
	}
	return last
}

// parseEndingNumbers interpreta o número de uma casa: "1", "1, 2" ou "1-3".
func parseEndingNumbers(s string) []int {
	var out []int
	for _, field := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '.' }) {
		from, to, isRange := strings.Cut(field, "-")
		a, err := strconv.Atoi(from)
		if err != nil || a < 1 {
			continue
		}
		b := a
		if isRange {
			if b, err = strconv.Atoi(to); err != nil || b < a || b > a+20 {
				continue
			}
		}
		for n := a; n <= b; n++ {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return []int{1}
	}
	return out
}
