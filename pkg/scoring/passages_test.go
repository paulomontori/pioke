package scoring

import "testing"

func notesWith(lyrics []string, scores []float64) Result {
	r := Result{CoverageScore: 100}
	for i, l := range lyrics {
		r.Notes = append(r.Notes, NoteBreakdown{
			ReferenceNote: ReferenceNote{StartMS: int64(i) * 300, DurationMS: 300, Lyric: l},
			Score:         scores[i],
		})
	}
	return r
}

func TestPassages(t *testing.T) {
	r := notesWith(
		[]string{"Pa", "ra", "béns ", "pra ", "vo", "cê ", "nes", "ta ", "da", "ta ", "que", "ri", "da "},
		[]float64{90, 90, 90, 90, 90, 90, 40, 40, 40, 40, 40, 100, 100},
	)
	got := r.Passages()
	if len(got) != 2 || got[0].Lyric != "Parabéns pra você" || got[1].Lyric != "nesta data querida" {
		t.Fatalf("trechos = %+v", got)
	}
	if got[1].StartMS != 1800 {
		t.Errorf("início do segundo trecho = %d", got[1].StartMS)
	}
	best, worst, ok := r.BestAndWorst()
	if !ok || best.Lyric != got[0].Lyric || worst.Lyric != got[1].Lyric {
		t.Errorf("melhor = %+v, pior = %+v", best, worst)
	}
}

func TestPassagesBreakOnPauseAndHandleNoLyrics(t *testing.T) {
	r := notesWith(make([]string, 14), make([]float64, 14))
	r.Notes[2].DurationMS = 100
	for i := 3; i < 14; i++ {
		r.Notes[i].StartMS += 2000
	}
	got := r.Passages()
	// 3 notas, pausa, 10 notas e uma sobra, que se junta às 10
	if len(got) != 2 || got[1].StartMS != r.Notes[3].StartMS {
		t.Errorf("trechos = %+v", got)
	}
	if _, _, ok := r.BestAndWorst(); ok {
		t.Error("trechos empatados não têm melhor e pior")
	}
	if _, _, ok := (Result{}).BestAndWorst(); ok {
		t.Error("sem notas não há trechos")
	}
}

func TestPassagesLeftoverCountsInScore(t *testing.T) {
	r := notesWith([]string{"a", "b", "c", "d", "e ", "fim"}, []float64{100, 100, 100, 100, 100, 40})
	got := r.Passages()
	if len(got) != 1 || got[0].Lyric != "abcde fim" || got[0].Score != 90 {
		t.Errorf("trechos = %+v", got)
	}
}

func TestVerdict(t *testing.T) {
	notes := make([]NoteBreakdown, 1)
	tests := map[Verdict]Result{
		VerdictNoMelody:    {},
		VerdictNoVoice:     {Notes: notes},
		VerdictSpeakerOnly: {Notes: notes, CoverageScore: 100, SpeakerOnly: true},
		VerdictOK:          {Notes: notes, CoverageScore: 50},
	}
	for want, r := range tests {
		if got := r.Verdict(); got != want {
			t.Errorf("Verdict = %v, esperado %v", got, want)
		}
	}
}
