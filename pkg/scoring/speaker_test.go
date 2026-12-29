package scoring

import (
	"math"
	"math/rand"
	"slices"
	"testing"

	"pioke/pkg/model"
	"pioke/pkg/parser"
	"pioke/pkg/song"
	"pioke/pkg/songfile"
	"pioke/pkg/synth"
)

func guideSong() *model.Karaoke {
	var syl []songfile.Syllable
	for i, p := range []string{"G4", "G4", "A4", "G4", "C5", "B4", "E4", "A3"} {
		syl = append(syl, songfile.Syllable{Text: "la", OffsetMS: int64(i) * 400, DurationMS: 400, Pitch: p})
	}
	return parser.FromSong(&songfile.Song{Timeline: []songfile.TimelineEvent{{DurationMS: 3200, ChordStr: "C", Syllables: syl}}})
}

// micCapture simulates the microphone picking up the stereo audio from the speakers: lower volume,
// noise and an echo.
func micCapture(stereo []byte) []float64 {
	in := DecodePCM16Mono(stereo)
	out := make([]float64, len(in)/2)
	rng := rand.New(rand.NewSource(1))
	const echo = testSampleRate * 20 / 1000
	for i := range out {
		out[i] = 0.4*in[2*i] + 0.002*rng.NormFloat64()
		if i >= echo {
			out[i] += 0.12 * in[2*(i-echo)]
		}
	}
	return out
}

// sing simulates a voice in tune: a vibrato of 40 cents and a small deviation of its own on each
// note.
func sing(s *model.Karaoke) []float64 {
	rng := rand.New(rand.NewSource(2))
	var out []float64
	phase := 0.0
	for _, n := range ExtractReferenceNotes(s) {
		offset := rng.NormFloat64() * 10
		for i := range int(n.DurationMS) * testSampleRate / 1000 {
			cents := offset + 40*math.Sin(2*math.Pi*5.5*float64(i)/testSampleRate)
			phase += 2 * math.Pi * n.FreqHz * math.Pow(2, cents/1200) / testSampleRate
			out = append(out, 0.3*math.Sin(phase)+0.12*math.Sin(2*phase))
		}
	}
	return out
}

// addVoice adds a voice, with the given gain relative to the volume of the recording.
func addVoice(recording, voice []float64, gain float64) []float64 {
	g := gain * rmsOf(recording) / rmsOf(voice)
	out := make([]float64, max(len(recording), len(voice)))
	copy(out, recording)
	for i, v := range voice {
		out[i] += g * v
	}
	return out
}

func TestSpeakerOnlyRecordingIsFlagged(t *testing.T) {
	delay := make([]float64, 80*testSampleRate/1000) // the sound takes a while to go out and come back
	for _, file := range []string{"parabens.yaml", "peixe-vivo.musicxml"} {
		s, err := song.LoadSong("../../songs/" + file)
		if err != nil {
			t.Fatal(err)
		}
		voice := append(slices.Clone(delay), sing(s)...)
		for _, timbre := range []synth.Timbre{synth.TimbreReal, synth.TimbreAdditive} {
			for name, played := range map[string][]byte{
				"with guide":    synth.RenderSongWithTimbre(s, timbre),
				"without guide": synth.RenderBackingWithTimbre(s, timbre),
			} {
				speaker := append(slices.Clone(delay), micCapture(played)...)
				check := func(what string, recording []float64, want bool) {
					r := Score(s, encodePCM16Mono(recording), testSampleRate, 0, PresetMedium, played)
					if r.SpeakerOnly != want {
						t.Errorf("%s, %s, %s, %s: SpeakerOnly = %v", file, timbre, name, what, r.SpeakerOnly)
					}
				}
				check("speakers only", speaker, true)
				check("voice softer than the speakers", addVoice(speaker, voice, 0.5), false)
				check("voice along with the speakers", addVoice(speaker, voice, 1), false)
				check("voice only, with headphones", voice, false)
			}
		}
	}
}

func TestSpeakerOnlyNeedsThePlayedAudio(t *testing.T) {
	s := guideSong()
	recording := micCapture(synth.RenderSongWithTimbre(s, synth.TimbreAdditive))
	if r := Score(s, encodePCM16Mono(recording), testSampleRate, 0, PresetMedium, nil); r.SpeakerOnly {
		t.Error("without the audio played it can't be concluded that there were only the speakers")
	}
}

func TestSingingInTuneScoresWell(t *testing.T) {
	s := guideSong()
	if r := Score(s, encodePCM16Mono(sing(s)), testSampleRate, 0, PresetMedium, nil); r.FinalScore < 80 {
		t.Errorf("singing in tune got %.0f", r.FinalScore)
	}
}

func TestBackingLastsTheWholeSong(t *testing.T) {
	s := guideSong()
	for _, timbre := range synth.Timbres {
		if pcm := synth.RenderBackingWithTimbre(s, timbre); len(pcm) < 3200*testSampleRate/1000*4 {
			t.Errorf("%s: accompaniment of %d bytes, shorter than the song", timbre, len(pcm))
		}
	}
}
