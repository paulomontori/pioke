package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"pioke/pkg/audio"
	"pioke/pkg/cliflags"
	"pioke/pkg/playback"
	"pioke/pkg/scoring"
	"pioke/pkg/song"
	"pioke/pkg/songfile"
	"pioke/pkg/synth"
)

// runScore implementa o subcomando "score": avalia uma gravação salva por -record (ver
// playback.RecordingMeta) contra a melodia de referência da música original, sob o nível de
// dificuldade escolhido, e imprime o resultado no terminal.
func runScore(args []string) {
	fs := flag.NewFlagSet("score", flag.ExitOnError)
	level := fs.String("level", "medium", "Nível de dificuldade: easy, medium ou hard")
	songFile := fs.String("song", "", "Caminho da música de referência (padrão: a música gravada nos metadados da gravação)")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "uso: pioke-cli score <gravacao.wav> [-level easy|medium|hard] [-song musica.yaml]")
		fs.PrintDefaults()
	}
	positional, err := cliflags.ParseInterspersed(fs, args)
	if err != nil || len(positional) != 1 {
		fs.Usage()
		os.Exit(1)
	}
	wavPath := positional[0]

	meta, err := loadRecordingMeta(wavPath)
	if err != nil {
		log.Fatalf("erro ao carregar metadados da gravação: %v", err)
	}

	sf := *songFile
	if sf == "" {
		sf = meta.SongFile
	}
	if sf == "" {
		log.Fatalf("não foi possível determinar a música de referência (metadados sem song_file) — informe com -song")
	}

	s, err := song.LoadSong(sf)
	if err != nil {
		log.Fatalf("erro ao carregar a música %s: %v\n", sf, err)
	}

	// A nota compara com a música como ela tocou, no mesmo tom e velocidade.
	s = playback.Options{Transpose: meta.Transpose, Speed: meta.Speed}.Arrange(s)

	preset, err := scoring.PresetByName(*level)
	if err != nil {
		log.Fatalf("%v", err)
	}

	pcm, sampleRate, channels, err := audio.ReadWAV(wavPath)
	if err != nil {
		log.Fatalf("erro ao ler gravação %s: %v", wavPath, err)
	}
	if channels != 1 {
		log.Fatalf("gravação %s tem %d canais; esperado mono (1 canal)", wavPath, channels)
	}

	result := scoring.Score(playback.Until(s, meta.StoppedAtMS), pcm, sampleRate, meta.PlaybackOffsetMS, preset, playedAudio(s, meta))
	title := meta.SongTitle
	if title == "" {
		title = wavPath
	}
	printScoreReport(title, result, partialLabel(s, meta.StoppedAtMS))
}

// playedAudio refaz o áudio que tocou durante a gravação, ou retorna nil se os metadados não dizem com
// que timbre foi.
func playedAudio(s *songfile.Song, meta playback.RecordingMeta) []byte {
	if meta.Timbre == "" {
		return nil
	}
	timbre, err := synth.ParseTimbre(meta.Timbre)
	if err != nil {
		return nil
	}
	return playback.Render(s, playback.Options{Timbre: timbre, NoGuide: meta.NoGuide, GuideVolume: meta.GuideVolume})
}

// loadRecordingMeta lê o .json de metadados salvo ao lado do .wav pelo modo -record (mesmo nome
// base, ver playback.finishRecording).
func loadRecordingMeta(wavPath string) (playback.RecordingMeta, error) {
	metaPath := strings.TrimSuffix(wavPath, filepath.Ext(wavPath)) + ".json"
	data, err := os.ReadFile(metaPath)
	if err != nil {
		return playback.RecordingMeta{}, fmt.Errorf("não foi possível ler %s (esperado ao lado do WAV, gerado por -record): %w", metaPath, err)
	}
	var meta playback.RecordingMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return playback.RecordingMeta{}, fmt.Errorf("metadados inválidos em %s: %w", metaPath, err)
	}
	return meta, nil
}

// partialLabel avisa até onde vale a nota de uma música interrompida em stoppedAtMS; é vazio se ela tocou
// até o fim.
func partialLabel(s *songfile.Song, stoppedAtMS int64) string {
	if stoppedAtMS <= 0 {
		return ""
	}
	clock := func(ms int64) string { return fmt.Sprintf("%02d:%02d", ms/60000, ms/1000%60) }
	return fmt.Sprintf("Nota parcial: a música foi parada em %s de %s.", clock(stoppedAtMS), clock(s.TotalDurationMS()))
}

// printScoreReport imprime o resultado da avaliação no terminal: pontuação final, os três
// componentes que a compõem, e o detalhamento por nota (sílaba, se coberta, desvio de afinação em
// cents e desvio de onset em ms).
func printScoreReport(title string, result scoring.Result, partial string) {
	fmt.Printf("\n%s — nível %s\n", title, result.Preset.Name)
	if partial != "" {
		fmt.Println(partial)
	}
	switch result.Verdict() {
	case scoring.VerdictNoMelody:
		fmt.Println("Esta música não tem a melodia cadastrada, então não dá para avaliar o canto.")
		return
	case scoring.VerdictNoVoice:
		fmt.Println("Nenhuma voz foi captada. Confira se o microfone certo está ligado.")
		return
	}
	fmt.Printf("Pontuação final: %.0f/100\n", result.FinalScore)
	fmt.Printf("  Afinação:  %5.1f  (peso %.0f%%)\n", result.PitchScore, result.Preset.WeightPitch)
	fmt.Printf("  Ritmo:     %5.1f  (peso %.0f%%)\n", result.RhythmScore, result.Preset.WeightRhythm)
	fmt.Printf("  Cobertura: %5.1f  (peso %.0f%%)\n", result.CoverageScore, result.Preset.WeightCoverage)

	if result.SpeakerOnly {
		fmt.Println("\nAviso: a gravação parece ter só o som da caixa, sem ninguém cantando.")
		fmt.Println("Essa nota não é confiável. Cante mais perto do microfone ou use fone de ouvido.")
	}

	if best, worst, ok := result.BestAndWorst(); ok {
		fmt.Printf("\nMelhor trecho:  %q (%.0f)\n", best.Lyric, best.Score)
		fmt.Printf("Para melhorar:  %q (%.0f)\n", worst.Lyric, worst.Score)
	}

	fmt.Println("\nDetalhamento por nota (* = começo mais tolerante):")
	for _, nb := range result.Notes {
		lyric := nb.Lyric
		if lyric == "" {
			lyric = "(sem sílaba)"
		}
		if !nb.Covered {
			if nb.RhythmScore > 0 || nb.OnsetDeviationMS != 0 {
				fmt.Printf("  [%6dms] %-4s %-12s -- sem afinação capturada na janela da nota (onset %+dms)\n", nb.StartMS, nb.Pitch, lyric, nb.OnsetDeviationMS)
			} else {
				fmt.Printf("  [%6dms] %-4s %-12s -- sem voz detectada\n", nb.StartMS, nb.Pitch, lyric)
			}
			continue
		}
		warmupMark := ""
		if nb.Warmup {
			warmupMark = " *"
		}
		octaveMark := ""
		if nb.OctaveCorrected {
			octaveMark = " (oitava)"
		}
		fmt.Printf("  [%6dms] %-4s %-12s afinação %5.1f (%+.0fct%s)  ritmo %5.1f (%+dms)  nota %5.1f%s\n",
			nb.StartMS, nb.Pitch, lyric, nb.PitchScore, nb.CentsDeviation, octaveMark, nb.RhythmScore, nb.OnsetDeviationMS, nb.Score, warmupMark)
	}

	worst := worstNotes(result.Notes, 3)
	if len(worst) > 0 {
		fmt.Println("\nPontos de atenção:")
		for _, nb := range worst {
			lyric := nb.Lyric
			if lyric == "" {
				lyric = "(sem sílaba)"
			}
			fmt.Printf("  [%6dms] %-4s %-12s nota %.1f\n", nb.StartMS, nb.Pitch, lyric, nb.Score)
		}
	}
}

// worstNotes retorna até n notas cobertas com a menor pontuação combinada — as candidatas mais
// úteis pra mostrar como feedback de "essa parte você mandou mal".
func worstNotes(notes []scoring.NoteBreakdown, n int) []scoring.NoteBreakdown {
	var covered []scoring.NoteBreakdown
	for _, nb := range notes {
		if nb.Covered {
			covered = append(covered, nb)
		}
	}
	sort.Slice(covered, func(i, j int) bool { return covered[i].Score < covered[j].Score })
	if len(covered) > n {
		covered = covered[:n]
	}
	return covered
}
