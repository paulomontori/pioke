// Package cli implementa a linha de comando do PioKe, compartilhada pelos dois pontos de entrada
// (main.go na raiz e cmd/pioke-cli).
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"pioke/pkg/audio"
	"pioke/pkg/cliflags"
	"pioke/pkg/playback"
	"pioke/pkg/scoring"
	"pioke/pkg/song"
	"pioke/pkg/soundfont"
	"pioke/pkg/synth"
	"pioke/pkg/ui/gui"
	"pioke/pkg/ui/tui"
)

const (
	defaultSong = "songs/atirei-o-pau-no-gato.musicxml"
	songsDir    = "songs"

	uiTUI = "tui"
	uiGUI = "gui"
)

// Main executa o PioKe com os argumentos informados (sem o nome do programa) e retorna o código de
// saída do processo.
func Main(args []string) int {
	// O subcomando "score" tem suas próprias flags e não passa pelo fluxo de reprodução.
	if len(args) > 0 && args[0] == "score" {
		runScore(args[1:])
		return 0
	}

	if len(args) == 1 && (args[0] == "-version" || args[0] == "--version") {
		fmt.Println("PioKe", version)
		return 0
	}

	cfg, err := parsePlayArgs(args, os.Stderr)
	switch {
	case errors.Is(err, flag.ErrHelp):
		return 0
	case err != nil:
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if err := play(cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// playConfig é o resultado da leitura da linha de comando de reprodução.
type playConfig struct {
	ui         string
	outputFile string
	opts       playback.Options
	preset     scoring.ScoringPreset
}

func parsePlayArgs(args []string, output io.Writer) (playConfig, error) {
	fs := flag.NewFlagSet("pioke", flag.ContinueOnError)
	fs.SetOutput(output)
	out := fs.String("out", "", "Em vez de tocar, salva a música neste arquivo, em MP3 ou WAV conforme a extensão (ex: musica.mp3)")
	timbreName := fs.String("timbre", "", "Timbre: real (padrão, instrumentos gravados), additive (sintetizador, mais leve) ou karplus (corda dedilhada)")
	font := fs.String("soundfont", "", "Arquivo .sf2 com outros instrumentos para o timbre real (padrão: "+localFontName+", se existir na pasta do programa)")
	record := fs.Bool("record", false, "Grava o microfone durante a reprodução (salvo em recordings/), para avaliar a qualidade do canto depois")
	guide := fs.Bool("guide", true, "Toca a melodia guia; use -guide=false para gravar com caixa de som, sem o guia vazar no microfone")
	guideVolume := fs.Int("guide-volume", 100, "Volume da melodia guia em relação ao normal, de 1 a 100")
	level := fs.String("level", "medium", "Nível de dificuldade da nota mostrada depois de cantar com -record: easy, medium ou hard")
	transpose := fs.Int("transpose", 0, "Muda o tom, em semitons, de -12 a 12 (ex: -2 desce um tom)")
	speed := fs.Int("speed", 100, "Velocidade da música, em porcentagem da original, de 50 a 150")
	uiName := fs.String("ui", "", "Interface: tui (terminal) ou gui (janela gráfica com seleção de músicas); a padrão é "+defaultUI)
	fs.Usage = func() {
		fmt.Fprintln(output, "uso: pioke [flags] [musica]\n     pioke score <gravacao.wav> [flags]\n     pioke -version")
		fs.PrintDefaults()
	}

	positional, err := cliflags.ParseInterspersed(fs, args)
	if err != nil {
		return playConfig{}, err
	}
	timbre, err := synth.ParseTimbre(*timbreName)
	if err != nil {
		return playConfig{}, err
	}
	if *out != "" {
		if *out, err = audio.ExportPath(*out); err != nil {
			return playConfig{}, err
		}
	}
	if *font != "" {
		if err := soundfont.Use(*font); err != nil {
			return playConfig{}, err
		}
	}
	preset, err := scoring.PresetByName(*level)
	if err != nil {
		return playConfig{}, err
	}

	if *uiName == "" {
		*uiName = defaultUI
		if *out != "" || len(positional) > 0 {
			*uiName = uiTUI // já se sabe qual é a música: não há o que escolher na janela
		}
	}

	cfg := playConfig{
		ui:         *uiName,
		outputFile: *out,
		opts:       playback.Options{Timbre: timbre, Record: *record, NoGuide: !*guide, Transpose: *transpose, Speed: *speed, SongFile: defaultSong},
		preset:     preset,
	}
	if *guideVolume != 100 {
		cfg.opts.GuideVolume = *guideVolume
	}
	switch {
	case *guideVolume < 1 || *guideVolume > 100:
		return playConfig{}, fmt.Errorf("volume da guia fora do limite: %d (use de 1 a 100, ou -guide=false para desligar)", *guideVolume)
	case cfg.ui != uiTUI && cfg.ui != uiGUI:
		return playConfig{}, fmt.Errorf("interface desconhecida: %q (use tui ou gui)", cfg.ui)
	case *transpose < -playback.MaxTranspose || *transpose > playback.MaxTranspose:
		return playConfig{}, fmt.Errorf("tom fora do limite: %d (use de -%d a %d)", *transpose, playback.MaxTranspose, playback.MaxTranspose)
	case *speed < playback.MinSpeed || *speed > playback.MaxSpeed:
		return playConfig{}, fmt.Errorf("velocidade fora do limite: %d (use de %d a %d)", *speed, playback.MinSpeed, playback.MaxSpeed)
	case cfg.outputFile != "" && cfg.opts.Record:
		return playConfig{}, errors.New("-out só salva a música, sem tocar: não use junto com -record")
	case len(positional) > 1:
		return playConfig{}, fmt.Errorf("informe só uma música (recebido: %q)", positional)
	case cfg.ui == uiGUI && (cfg.outputFile != "" || len(positional) > 0):
		return playConfig{}, errors.New("com -ui gui a música é escolhida na tela: use o botão Exportar MP3 em vez de -out e não informe um arquivo")
	}
	if len(positional) == 1 {
		cfg.opts.SongFile = positional[0]
	}
	return cfg, nil
}

// givenFlags retorna os nomes das flags presentes em args.
func givenFlags(args []string) map[string]bool {
	given := map[string]bool{}
	for _, arg := range args {
		if name := strings.TrimLeft(arg, "-"); name != arg {
			name, _, _ = strings.Cut(name, "=")
			given[name] = true
		}
	}
	return given
}

func play(cfg playConfig) error {
	if path := localFont(); path != "" {
		soundfont.UseLazily(path) // sem efeito se -soundfont já escolheu os instrumentos
	}
	if cfg.ui == uiGUI {
		if err := enterAppDir(); err != nil {
			return err
		}
		return gui.NewApp(songsDir, cfg.opts, cfg.preset, givenFlags(os.Args[1:])).Run()
	}

	if cfg.opts.SongFile == defaultSong && cfg.outputFile == "" {
		if err := enterAppDir(); err != nil {
			return err
		}
	}
	s, err := song.LoadSong(cfg.opts.SongFile)
	if err != nil {
		return fmt.Errorf("erro ao carregar a música %s: %w", cfg.opts.SongFile, err)
	}
	s = cfg.opts.Arrange(s)
	if cfg.outputFile != "" {
		if err := playback.Export(s, cfg.outputFile, cfg.opts); err != nil {
			return fmt.Errorf("erro ao exportar a música: %w", err)
		}
		fmt.Println("Música salva em", cfg.outputFile)
		return nil
	}
	recording, err := playback.Run(s, tui.NewTUI(), cfg.opts)
	if recording != nil {
		fmt.Println("\nCalculando sua nota...")
		printScoreReport(s.Title, recording.Score(cfg.preset), partialLabel(s, recording.StoppedAtMS))
	} else if err == nil && cfg.opts.Record && !playback.Scorable(s) {
		fmt.Println("\nEsta música não tem letra ou não tem a melodia, então não vale nota.")
	}
	return err
}
