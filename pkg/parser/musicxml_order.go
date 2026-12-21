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
	played := make([]int, len(marks))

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
		played[i]++

		if replaying && m.toCoda {
			if coda := slices.IndexFunc(marks[i+1:], func(m jumpMarks) bool { return m.coda }); coda >= 0 {
				i += 1 + coda
				replaying = false
				repeatStart, pass = i, 1
				continue
			}
		}
		// O Fine encerra a música depois de um salto, ou na última passagem de um trecho com casas, se
		// não sobrou nenhuma casa adiante para ela. Nas outras vezes, a música segue.
		sectionLast := lastSectionPass(marks, repeatStart)
		if m.fine && (len(jumpedFrom) > 0 || played[i] > 1 && pass == sectionLast && !endingAhead(marks, i+1, pass)) {
			break
		}

		if m.repeatEnd && !replaying {
			times := m.repeatTimes
			if times == 0 {
				times = 2
			}
			if pass < max(times, sectionLast) {
				pass++
				i = repeatStart
				continue
			}
			repeatStart, pass = i+1, 1
		} else if m.ending != nil && slices.Contains(m.ending, lastPass) && !endingAhead(marks, i+1, 0) {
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

// lastSectionPass retorna a maior passagem citada nas casas do trecho que começa em start e vai até o
// próximo início de repetição. Um trecho pode ter mais de um grupo de casas.
func lastSectionPass(marks []jumpMarks, start int) int {
	last := 0
	for i := start; i < len(marks) && (i == start || !marks[i].repeatStart); i++ {
		if marks[i].ending != nil {
			last = max(last, slices.Max(marks[i].ending))
		}
	}
	return last
}

// endingAhead informa se há outra casa a partir de i, antes do próximo início de repetição. Com pass
// diferente de 0, só conta as casas dessa passagem.
func endingAhead(marks []jumpMarks, i, pass int) bool {
	for ; i < len(marks) && !marks[i].repeatStart; i++ {
		if marks[i].ending != nil && (pass == 0 || slices.Contains(marks[i].ending, pass)) {
			return true
		}
	}
	return false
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
