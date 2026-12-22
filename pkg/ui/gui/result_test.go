package gui

import (
	"testing"

	"pioke/pkg/scoring"
)

func TestProblemMessageOnlyWithoutScore(t *testing.T) {
	if title, _ := problemMessage(scoring.VerdictOK); title != "" {
		t.Errorf("nota válida mostrou %q", title)
	}
	for _, v := range []scoring.Verdict{scoring.VerdictNoMelody, scoring.VerdictNoVoice, scoring.VerdictSpeakerOnly} {
		if title, hint := problemMessage(v); title == "" || hint == "" {
			t.Errorf("veredito %v sem explicação", v)
		}
	}
}
