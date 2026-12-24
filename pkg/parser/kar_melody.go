package parser

import (
	"cmp"
	"math"
	"regexp"
	"slices"

	"pioke/pkg/model"
)

const (
	// syncToleranceMS é a distância até a qual uma nota e uma sílaba contam como juntas.
	syncToleranceMS = 120
	// chordSpreadMS é a distância entre notas de um mesmo acorde tocado à mão.
	chordSpreadMS = 15
	// extendNoteMS é o maior intervalo entre notas que ainda contam como da mesma sílaba.
	extendNoteMS = 400

	// Mínimos para uma faixa ser a melodia. Abaixo deles a música não vale nota: avaliar o canto contra a
	// faixa errada seria pior.
	minMelodyCoverage       = 0.6
	minNamedMelodyCoverage  = 0.4
	minMelodyPrecision      = 0.55
	minNamedMelodyPrecision = 0.3
	minDuetCoverage         = 0.45
	clearPrecision          = 0.75
	minMelodyScore          = 0.6

	// interludeMS é a distância até a letra a partir da qual uma nota não conta em precision: a faixa da
	// melodia às vezes também faz os solos.
	interludeMS = 1500
)

var secondVoiceNameRe = regexp.MustCompile(`(?i)\b(harmony|harmonies|harm|back\w*|bkg|bgv|second|segunda|2nd|chorus|choir|coro|duet)\b`)

var (
	melodyTrackNameRe = regexp.MustCompile(`(?i)\b(mel|melod\w*|voc\w*|voic\w*|vox|voz|vozes|lead vo\w*|canto|cantor\w*|singer|sing)\b`)
	// padNameRe são sons de teclado que imitam voz, e não alguém cantando.
	padNameRe = regexp.MustCompile(`(?i)\b(pad|syn\w*|space|strings|aahs?|oohs?|doos?)\b`)
)

// melodyFit mede o quanto uma faixa acompanha a letra. coverage é a parte das sílabas que têm uma nota
// começando junto, precision a parte das notas perto da letra que têm uma sílaba, e solo a parte dos instantes com uma
// nota só. As duas primeiras se completam: um chimbal acompanha todas as sílabas mas tem notas demais, e um
// baixo tem poucas notas mas não acompanha a letra.
type melodyFit struct {
	coverage, precision, solo float64
	named, vocalRange         bool
	second                    bool // o nome diz que é a segunda voz ou um coro
	bass                      bool // instrumento de baixo
}

func (f melodyFit) score() float64 {
	s := 0.45*f.coverage + 0.3*f.precision + 0.15*f.solo
	if f.named {
		s += 0.1
	}
	if f.vocalRange {
		s += 0.05
	}
	if f.second {
		s -= 0.1 // o bastante para a principal ganhar quando as duas cantam a mesma letra
	}
	return s
}

func (f melodyFit) convincing() bool {
	coverage, precision := minMelodyCoverage, minMelodyPrecision
	switch {
	case f.named:
		coverage, precision = minNamedMelodyCoverage, minNamedMelodyPrecision
	case f.precision >= 0.9 && f.solo >= 0.9 && !f.bass:
		coverage = minDuetCoverage // só toca junto com a letra: um dos cantores de um dueto
	}
	// Uma base de acordes ou um baixo movimentado também acerta muitas sílabas, mas com notas de sobra.
	if !f.named && f.precision < clearPrecision && (f.solo < 0.85 || f.bass) {
		return false
	}
	return f.coverage >= coverage && f.precision >= precision && f.score() >= minMelodyScore
}

// findMelody retorna o índice da faixa cantada, ou -1 se nenhuma convence. O arquivo não diz qual é.
func findMelody(tracks []midiTrack, lyrics []model.Syllable) int {
	sung := distinctStarts(lyrics, func(s model.Syllable) int64 { return s.StartMS }, 0)
	if len(sung) == 0 {
		return -1
	}
	best, bestScore := -1, 0.0
	for i, t := range tracks {
		if t.Drums {
			continue
		}
		if fit := fitMelody(t, sung); fit.convincing() && fit.score() > bestScore {
			best, bestScore = i, fit.score()
		}
	}
	return best
}

func fitMelody(t midiTrack, sung []int64) melodyFit {
	onsets := distinctStarts(t.Notes, func(n model.Note) int64 { return n.StartMS }, chordSpreadMS)
	keys := 0
	for _, n := range t.Notes {
		keys += n.Key
	}
	average := keys / len(t.Notes)

	solo := 0
	for i, from := 0, 0; i < len(onsets); i++ {
		n := 0
		for from+n < len(t.Notes) && (i+1 == len(onsets) || t.Notes[from+n].StartMS < onsets[i+1]) {
			n++
		}
		if n == 1 {
			solo++
		}
		from += n
	}
	pairs := float64(len(pairStarts(sung, onsets)))
	return melodyFit{
		coverage:   pairs / float64(len(sung)),
		precision:  pairs / float64(max(countNear(onsets, sung, interludeMS), 1)),
		solo:       float64(solo) / float64(len(onsets)),
		named:      melodyTrackNameRe.MatchString(t.Name) && !padNameRe.MatchString(t.Name),
		vocalRange: average >= 48 && average <= 79, // Dó3 a Sol5
		second:     secondVoiceNameRe.MatchString(t.Name),
		bass:       t.Program >= 33 && t.Program <= 40,
	}
}

// distinctStarts retorna os inícios em ordem, juntando os que estão a até spread ms do anterior.
func distinctStarts[T any](items []T, start func(T) int64, spread int64) []int64 {
	var out []int64
	for _, item := range items {
		if ms := start(item); len(out) == 0 || ms > out[len(out)-1]+spread {
			out = append(out, ms)
		}
	}
	return out
}

// countNear conta quantos instantes de a estão a até distance ms de algum de b.
func countNear(a, b []int64, distance int64) int {
	n, j := 0, 0
	for _, at := range a {
		for j < len(b) && b[j] < at-distance {
			j++
		}
		if j < len(b) && b[j] <= at+distance {
			n++
		}
	}
	return n
}

// pairStarts associa, em ordem, cada instante de a ao mais próximo de b dentro da tolerância. Cada instante
// entra em um par só. Retorna pares de índices.
func pairStarts(a, b []int64) [][2]int {
	var pairs [][2]int
	j := 0
	for i, at := range a {
		for j < len(b) && b[j] < at-syncToleranceMS {
			j++
		}
		// Avança enquanto a próxima nota estiver mais perto desta sílaba do que a atual, sem tomar a nota
		// que combina melhor com a sílaba seguinte.
		for j+1 < len(b) && abs64(b[j+1]-at) < abs64(b[j]-at) && (i+1 == len(a) || abs64(b[j+1]-at) <= abs64(b[j+1]-a[i+1])) {
			j++
		}
		if j < len(b) && abs64(b[j]-at) <= syncToleranceMS {
			pairs = append(pairs, [2]int{i, j})
			j++
		}
	}
	return pairs
}

// extractMelody escolhe a faixa cantada e a passa de tracks para k.Melody. Num dueto, em que cada cantor tem
// sua faixa, junta as das outras vozes nas sílabas que a principal não canta.
func extractMelody(k *model.Karaoke, tracks []midiTrack) {
	main := findMelody(tracks, k.Lyrics)
	if main < 0 {
		return
	}
	k.MelodyProgram = tracks[main].Program
	pending := make([]int, len(k.Lyrics)) // sílabas ainda sem nota
	for i := range pending {
		pending[i] = i
	}
	for voice := main; voice >= 0; voice = findOtherVoice(tracks, k.Lyrics, pending) {
		var sung []model.Note
		sung, tracks[voice].Notes = sing(tracks[voice].Notes, k.Lyrics, pending)
		k.Melody = append(k.Melody, sung...)
		done := map[int]bool{}
		for _, n := range sung {
			done[n.Syllable] = true
		}
		left := slices.DeleteFunc(slices.Clone(pending), func(i int) bool { return done[i] })
		if len(left) == len(pending) {
			break
		}
		pending = left
	}
	slices.SortStableFunc(k.Melody, func(a, b model.Note) int { return cmp.Compare(a.StartMS, b.StartMS) })
}

// findOtherVoice procura a faixa de outro cantor para as sílabas pending, ou retorna -1. Só vale a que canta a
// maioria delas e quase só toca junto com a letra, para um instrumento que passa por ali não virar voz.
func findOtherVoice(tracks []midiTrack, lyrics []model.Syllable, pending []int) int {
	const minSyllables, minShare, minCoverage, minPrecision, minSolo = 8, 0.08, 0.5, 0.85, 0.7
	if len(pending) < minSyllables || float64(len(pending)) < minShare*float64(len(lyrics)) {
		return -1
	}
	missing := make([]int64, len(pending))
	for i, s := range pending {
		missing[i] = lyrics[s].StartMS
	}
	missing = slices.Compact(missing)
	all := distinctStarts(lyrics, func(s model.Syllable) int64 { return s.StartMS }, 0)
	best, bestCoverage := -1, minCoverage
	for i, t := range tracks {
		if t.Drums || len(t.Notes) == 0 {
			continue
		}
		fit := fitMelody(t, all)
		if fit.precision < minPrecision || fit.solo < minSolo {
			continue
		}
		onsets := distinctStarts(t.Notes, func(n model.Note) int64 { return n.StartMS }, chordSpreadMS)
		if c := float64(len(pairStarts(missing, onsets))) / float64(len(missing)); c > bestCoverage {
			best, bestCoverage = i, c
		}
	}
	return best
}

// sing separa, das notas de uma faixa, as que cantam as sílabas indicadas: uma por vez, a mais aguda. As outras
// notas de cada acorde e as frases sem letra ficam em rest e voltam como acompanhamento.
func sing(notes []model.Note, lyrics []model.Syllable, syllables []int) (sung, rest []model.Note) {
	notes = slices.Clone(notes)
	slices.SortStableFunc(notes, func(a, b model.Note) int { return cmp.Compare(a.StartMS, b.StartMS) })
	var melody []model.Note
	for i := 0; i < len(notes); {
		end := i + 1
		for end < len(notes) && notes[end].StartMS <= notes[i].StartMS+chordSpreadMS {
			end++
		}
		top := i
		for j := i; j < end; j++ {
			if notes[j].Key > notes[top].Key {
				top = j
			}
		}
		for j := i; j < end; j++ {
			if j == top {
				melody = append(melody, notes[j])
			} else {
				rest = append(rest, notes[j])
			}
		}
		i = end
	}

	noteStarts, lyricStarts := make([]int64, len(melody)), make([]int64, len(syllables))
	for i, n := range melody {
		noteStarts[i] = n.StartMS
	}
	for i, s := range syllables {
		lyricStarts[i] = lyrics[s].StartMS
	}
	for _, p := range pairStarts(lyricStarts, noteStarts) {
		melody[p[1]].Syllable = syllables[p[0]]
	}
	sung, instrumental := splitInstrumental(melody, lyrics)
	rest = append(rest, instrumental...)
	slices.SortStableFunc(rest, func(a, b model.Note) int { return cmp.Compare(a.StartMS, b.StartMS) })
	return sung, rest
}

// splitInstrumental separa da melodia as frases que a mesma faixa toca sem letra, como introduções e
// respostas entre os versos: ninguém as canta, então não valem nota. Uma nota sem sílaba própria continua
// sendo canto se emenda na anterior e a sílaba ainda pode estar soando.
func splitInstrumental(melody []model.Note, lyrics []model.Syllable) (sung, instrumental []model.Note) {
	syllableMS, endMS := int64(math.MinInt64/2), int64(math.MinInt64/2)
	for _, n := range melody {
		if n.Syllable >= 0 {
			syllableMS = lyrics[n.Syllable].StartMS
		} else if n.StartMS > endMS+extendNoteMS || n.StartMS > syllableMS+maxLoneSyllableMS {
			instrumental = append(instrumental, n)
			continue
		}
		endMS = n.EndMS()
		sung = append(sung, n)
	}
	return sung, instrumental
}

// setLyricDurations faz cada sílaba durar até o fim das notas em que é cantada ou, sem melodia, até a
// seguinte.
func setLyricDurations(k *model.Karaoke) {
	lyrics := k.Lyrics
	ends := make([]int64, len(lyrics))
	syllable, last := -1, int64(0)
	for _, n := range k.Melody {
		if n.Syllable >= 0 {
			syllable = n.Syllable
		} else if n.StartMS > last+extendNoteMS {
			syllable = -1 // depois de uma pausa, já não é a mesma sílaba
		}
		last = n.EndMS()
		if syllable >= 0 {
			ends[syllable] = last
		}
	}
	next := int64(math.MaxInt64) // início da próxima sílaba que começa depois
	for i := len(lyrics) - 1; i >= 0; i-- {
		s := &lyrics[i]
		if i+1 < len(lyrics) && lyrics[i+1].StartMS > s.StartMS {
			next = lyrics[i+1].StartMS
		}
		end := ends[i]
		if end <= s.StartMS {
			end = s.StartMS + maxLoneSyllableMS
		}
		s.DurationMS = min(end, next) - s.StartMS
	}
}
