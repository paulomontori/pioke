package parser

import (
	"slices"
	"strconv"
	"strings"
)

// jumpMarks are the marks of a measure that change the playing order.
type jumpMarks struct {
	repeatStart bool
	repeatEnd   bool
	repeatTimes int   // times the part plays in all; 0 = default (2)
	ending      []int // passes in which the measure plays, if it is in a 1st/2nd ending

	segno, coda, toCoda, fine bool
	daCapo, dalSegno          bool
}

// maxPlayedMeasures protects against scores with contradictory marks.
const maxPlayedMeasures = 5000

// playOrder returns the indexes of the measures in the order they are played. In the part redone by
// a D.C. or D.S. the repeats are not taken again and only the last ending plays, as is the
// convention; from the Coda on the music goes back to normal. Each D.C. or D.S. is obeyed once.
func playOrder(marks []jumpMarks) []int {
	var order []int
	repeatStart, pass := 0, 1
	replaying := false // between a D.C./D.S. and the Coda or the point it jumped from
	jumpedFrom := map[int]bool{}
	played := make([]int, len(marks))

	for i := 0; i < len(marks) && len(order) < maxPlayedMeasures; {
		m := marks[i]
		if m.repeatStart && i != repeatStart {
			repeatStart, pass = i, 1
		}

		lastPass := 0 // last pass foreseen by the endings of this part; 0 = measure outside an ending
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
		// The Fine ends the music after a jump, or on the last pass of a part with endings, if
		// there is no ending left ahead for it. Otherwise, the music goes on.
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
			// End of the last ending: what comes next is another part.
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

// lastSectionPass returns the highest pass mentioned in the endings of the part that starts at
// start and goes up to the next repeat start. A part can have more than one group of endings.
func lastSectionPass(marks []jumpMarks, start int) int {
	last := 0
	for i := start; i < len(marks) && (i == start || !marks[i].repeatStart); i++ {
		if marks[i].ending != nil {
			last = max(last, slices.Max(marks[i].ending))
		}
	}
	return last
}

// endingAhead tells whether there is another ending from i on, before the next repeat start. With
// pass other than 0, only the endings of that pass count.
func endingAhead(marks []jumpMarks, i, pass int) bool {
	for ; i < len(marks) && !marks[i].repeatStart; i++ {
		if marks[i].ending != nil && (pass == 0 || slices.Contains(marks[i].ending, pass)) {
			return true
		}
	}
	return false
}

// lastEndingPass returns the highest pass mentioned in the group of consecutive endings that
// contains i.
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

// parseEndingNumbers interprets the number of an ending: "1", "1, 2" or "1-3".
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
