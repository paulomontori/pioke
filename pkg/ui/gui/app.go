package gui

import (
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"pioke/pkg/model"
	"pioke/pkg/playback"
	"pioke/pkg/profile"
	"pioke/pkg/scoring"
	"pioke/pkg/song"
	"pioke/pkg/synth"
)

type screenState int

const (
	screenSelect screenState = iota
	screenLoading
	screenPlayback
	screenScoring
	screenExporting
	screenResult
)

// App é o ponto de entrada da GUI: mantém a biblioteca de músicas, a tela de seleção e a tela de
// reprodução (reaproveitando GUIRenderer), alternando entre elas conforme o usuário escolhe uma
// música ou volta pra lista.
type App struct {
	library *song.Library
	sel     *SelectScreen
	player  *GUIRenderer
	state   screenState

	// Valores iniciais, vindos da linha de comando; a tela de seleção permite mudar.
	opts playback.Options

	loadCh  <-chan loadedSong
	preset  scoring.ScoringPreset
	scoreCh <-chan scoring.Result
	result  *ResultScreen

	exportDir string
	volume    int        // volume da reprodução, de 0 a 100
	export    *exportJob // nil fora da tela de exportação

	profile  *profile.Profile
	given    map[string]bool // flags da linha de comando, que valem mais que as preferências salvas
	songFile string          // música tocando
	ticks    int
	restart  int // quadros até a música recomeçar com o novo tom ou velocidade; 0 = nada a fazer

	session *playback.Session // nil fora da tela de reprodução
}

// loadedSong é o resultado de carregar e sintetizar uma música em segundo plano.
type loadedSong struct {
	song *model.Song
	pcm  []byte
	opts playback.Options
	err  error
}

// exportJob é uma exportação em segundo plano.
type exportJob struct {
	title     string
	cancelled chan struct{}     // fechado quando a pessoa desiste
	done      chan exportResult // com buffer, pelo mesmo motivo de startLoading
}

type exportResult struct {
	path string
	err  error
}

// NewApp cria a aplicação GUI, que varre songsDir em busca de músicas quando Run é chamado.
// given diz quais flags a pessoa passou.
func NewApp(songsDir string, opts playback.Options, preset scoring.ScoringPreset, given map[string]bool) *App {
	return &App{
		given:   given,
		library: song.NewLibrary(songsDir),
		player:  NewGUIRenderer(),
		opts:    opts,
		preset:  preset,
		volume:  100,

		exportDir: filepath.Join(filepath.Dir(songsDir), "exports"),
	}
}

// Run configura a janela, varre a biblioteca de músicas e bloqueia rodando o loop do Ebiten até a
// janela ser fechada.
func (a *App) Run() error {
	ebiten.SetWindowSize(1280, 720)
	ebiten.SetWindowTitle("PioKe - Karaoke Player")
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)

	items, err := a.library.Scan()
	if err != nil {
		log.Printf("aviso: erro ao varrer biblioteca de músicas: %v", err)
	}
	a.profile, err = profile.Load(filepath.Join(filepath.Dir(a.exportDir), profile.FileName))
	if err != nil {
		log.Printf("aviso: %v", err)
	}
	a.usePreferences()
	a.sel = NewSelectScreen(items, Settings{
		Timbre: a.opts.Timbre,
		Record: a.opts.Record,
		Guide:  guideVolume(a.opts),
		Preset: a.preset,

		Transpose: a.opts.Transpose,
		Speed:     a.opts.Speed,

		LyricsOnly: a.profile.Preferences != nil && a.profile.Preferences.LyricsOnly,
	})
	a.sel.best = a.profile.Best

	err = ebiten.RunGame(a)
	// Fechar a janela no meio de uma música também precisa encerrar a reprodução: é isso que
	// salva a gravação do microfone em andamento.
	a.backToSelect()
	a.savePreferences()
	return err
}

// usePreferences aplica o que ficou salvo da última vez, menos o que veio pela linha de comando.
func (a *App) usePreferences() {
	p := a.profile.Preferences
	if p == nil {
		return
	}
	if t, err := synth.ParseTimbre(p.Timbre); err == nil && !a.given["timbre"] {
		a.opts.Timbre = t
	}
	if !a.given["guide"] && !a.given["guide-volume"] {
		a.opts.NoGuide = p.GuideVolume == 0
		a.opts.GuideVolume = min(max(p.GuideVolume, 0), 100)
	}
	if !a.given["record"] {
		a.opts.Record = p.Record
	}
	if preset, err := scoring.PresetByName(p.Level); err == nil && !a.given["level"] {
		a.preset = preset
	}
	a.volume = min(max(p.Volume, 0), 100)
}

func (a *App) savePreferences() {
	s := a.sel.Settings()
	a.profile.Preferences = &profile.Preferences{
		Timbre: string(s.Timbre), GuideVolume: s.Guide, Record: s.Record, Level: s.Preset.Name, Volume: a.volume,
		LyricsOnly: s.LyricsOnly,
	}
	if err := a.profile.Save(); err != nil {
		log.Printf("aviso: %v", err)
	}
}

// guideVolume retorna o volume da melodia guia pedido em opts, de 0 a 100.
func guideVolume(opts playback.Options) int {
	switch {
	case opts.NoGuide:
		return 0
	case opts.GuideVolume == 0:
		return 100
	default:
		return opts.GuideVolume
	}
}

func (a *App) Update() error {
	// Só no instante em que a tecla desce: segurar F11 não pode ficar alternando a cada frame.
	if inpututil.IsKeyJustPressed(ebiten.KeyF11) {
		ebiten.SetFullscreen(!ebiten.IsFullscreen())
	}
	switch a.state {
	case screenSelect:
		a.updateSelect()
	case screenLoading:
		a.updateLoading()
	case screenPlayback:
		a.updatePlayback()
	case screenScoring:
		a.updateScoring()
	case screenExporting:
		a.updateExporting()
	case screenResult:
		if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyEscape) || inpututil.IsKeyJustPressed(ebiten.KeySpace) {
			a.backToSelect()
		}
	}
	return nil
}

func (a *App) updateSelect() {
	switch a.sel.Update() {
	case actionPlay:
		a.startLoading(a.sel.Confirm().FilePath)
	case actionExport:
		a.startExport(*a.sel.Confirm())
	}
}

// startExport salva a música em MP3, com as opções escolhidas na tela, fora do loop do
// Ebiten.
func (a *App) startExport(item song.SongMetadata) {
	opts := a.sel.Settings().apply(a.opts)
	job := &exportJob{title: item.Title, cancelled: make(chan struct{}), done: make(chan exportResult, 1)}
	go func() {
		path, err := exportSong(a.library, item.FilePath, a.exportDir, opts, job.cancelled)
		job.done <- exportResult{path, err}
	}()
	a.export = job
	a.state = screenExporting
}

var errCancelled = errors.New("exportação cancelada")

func exportSong(library *song.Library, filePath, dir string, opts playback.Options, cancelled <-chan struct{}) (string, error) {
	s, err := library.GetSong(filePath)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	s = opts.Arrange(s)
	name := s.Title
	if label := opts.ArrangementLabel(); label != "" {
		name += " (" + label + ")"
	}
	path := playback.NewExportPath(dir, name)
	if err := playback.Export(s, path, opts); err != nil {
		return "", err
	}
	select {
	case <-cancelled:
		return "", errors.Join(errCancelled, os.Remove(path))
	default:
		return path, nil
	}
}

func (a *App) updateExporting() {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		a.backToSelect()
		return
	}
	select {
	case r := <-a.export.done:
		a.result = NewResultScreen(a.sel.fonts, a.export.title)
		if r.err != nil {
			log.Printf("erro ao exportar %s: %v", a.export.title, r.err)
			a.result.SetMessage("Não consegui exportar", "Confira o espaço em disco e se o PioKe pode gravar na pasta "+a.exportDir+".")
		} else {
			a.result.SetMessage("Música exportada", "Está em "+r.path+", ao lado da pasta de músicas.")
		}
		a.export = nil
		a.state = screenResult
	default:
	}
}

// startLoading carrega e sintetiza a música fora do loop do Ebiten: a síntese pode levar alguns
// segundos num Raspberry Pi e congelaria a janela.
func (a *App) startLoading(filePath string) {
	opts := a.sel.Settings().apply(a.opts)
	opts.SongFile = filePath
	opts.LeadIn = true
	a.songFile = filePath
	a.savePreferences() // já aqui, para não perder se o programa for encerrado à força
	// Com buffer: se a pessoa cancelar, ninguém lê o resultado e a goroutine ainda termina.
	ch := make(chan loadedSong, 1)
	go func() {
		s, err := a.library.GetSong(filePath)
		if err != nil {
			ch <- loadedSong{opts: opts, err: err}
			return
		}
		s = opts.Arrange(s)
		ch <- loadedSong{song: s, pcm: playback.Render(s, opts), opts: opts}
	}()
	a.loadCh = ch
	a.state = screenLoading
}

func (a *App) updateLoading() {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		a.backToSelect()
		return
	}

	select {
	case loaded := <-a.loadCh:
		if loaded.err != nil {
			log.Printf("erro ao carregar música %s: %v", loaded.opts.SongFile, loaded.err)
			a.backToSelect()
			return
		}
		a.player.DisplayHeader(loaded.song)
		a.session = playback.Start(loaded.song, a.player, loaded.pcm, loaded.opts)
		a.session.SetVolume(a.volume)
		switch {
		case !a.session.HasMic():
		case playback.Scorable(loaded.song):
			a.player.ShowNotes()
		default:
			a.player.ShowMessage("Música sem letra: grava sua voz, mas não vale nota")
		}
		a.loadCh = nil
		a.state = screenPlayback
	default:
	}
}

func (a *App) updatePlayback() {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		a.finishSong()
		return
	}

	// Enter também vale: é o "OK" dos controles remotos de TV, que não têm barra de espaço.
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) || inpututil.IsKeyJustPressed(ebiten.KeyP) || inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
		a.session.TogglePause()
	}

	// Reconhecer a nota custa algum processamento, então não a cada quadro.
	const voiceEveryTicks = 4
	if a.ticks++; a.ticks%voiceEveryTicks == 0 {
		if freq, ok := a.session.VoicePitch(); ok {
			a.player.AddVoice(freq)
		}
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyUp) {
		a.changeVolume(volumeStep)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyDown) {
		a.changeVolume(-volumeStep)
	}

	for _, c := range []struct {
		keys   []ebiten.Key
		option string
		step   int
	}{
		{[]ebiten.Key{ebiten.KeyRight}, optionTone, 1},
		{[]ebiten.Key{ebiten.KeyLeft}, optionTone, -1},
		{[]ebiten.Key{ebiten.KeyEqual, ebiten.KeyNumpadAdd}, optionSpeed, 1},
		{[]ebiten.Key{ebiten.KeyMinus, ebiten.KeyNumpadSubtract}, optionSpeed, -1},
	} {
		if slices.ContainsFunc(c.keys, inpututil.IsKeyJustPressed) {
			a.player.ShowMessage(a.sel.changeOption(c.option, c.step) + " (a música vai recomeçar)")
			a.restart = restartDelayTicks
		}
	}
	if a.restart > 0 {
		if a.restart--; a.restart == 0 {
			a.restartSong()
			return
		}
	}

	select {
	case <-a.session.Done():
		a.finishSong()
		return
	default:
	}
}

// restartDelayTicks é a espera (cerca de 1s) para a pessoa terminar de escolher o tom ou a velocidade antes
// de a música recomeçar.
const restartDelayTicks = 60

// restartSong recomeça a música com as opções atuais. O que já foi cantado, em outro tom ou velocidade, não
// vale nota.
func (a *App) restartSong() {
	a.session.Discard()
	a.session = nil
	a.startLoading(a.songFile)
}

const volumeStep = 10

func (a *App) changeVolume(delta int) {
	a.volume = min(max(a.volume+delta, 0), 100)
	a.session.SetVolume(a.volume)
	a.player.ShowMessage(fmt.Sprintf("Volume %d%%", a.volume))
}

// finishSong encerra a música, que tocou até o fim ou foi interrompida, e, se o canto foi gravado,
// começa a calcular a nota do que foi cantado.
func (a *App) finishSong() {
	session := a.session
	a.backToSelect()
	settings := a.sel.Settings()
	if !settings.Record || !session.HasSinging() {
		return
	}
	recording := session.Recording()
	if recording == nil {
		a.result = NewResultScreen(a.sel.fonts, session.Song().Title)
		a.result.SetMessage("Não consegui gravar sua voz", "Confira se há um microfone ligado e se o PioKe pode usá-lo.")
		a.state = screenResult
		return
	}

	preset := settings.Preset
	ch := make(chan scoring.Result, 1) // com buffer, pelo mesmo motivo de startLoading
	go func() { ch <- recording.Score(preset) }()
	a.scoreCh = ch
	a.result = NewResultScreen(a.sel.fonts, recording.Song.Title)
	a.result.SetPartial(recording.StoppedAtMS, recording.Song.TotalDurationMS())
	a.state = screenScoring
}

func (a *App) updateScoring() {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		a.backToSelect()
		return
	}
	select {
	case result := <-a.scoreCh:
		a.result.SetResult(result)
		a.updateRecord(result)
		a.scoreCh = nil
		a.state = screenResult
	default:
	}
}

// updateRecord guarda a nota se for um recorde. Uma música interrompida ou mais lenta que a original não
// conta.
func (a *App) updateRecord(result scoring.Result) {
	settings := a.sel.Settings()
	if a.result.partial != "" || settings.Speed < 100 || result.Verdict() != scoring.VerdictOK {
		return
	}
	previous, had := a.profile.Best(a.songFile, result.Preset.Name)
	isRecord := a.profile.Submit(a.songFile, result.Preset.Name, int(math.Round(result.FinalScore)))
	a.result.SetRecord(isRecord, had, previous)
	if isRecord {
		a.savePreferences()
	}
}

// backToSelect para a reprodução em andamento (se houver) e volta pra tela de seleção.
func (a *App) backToSelect() {
	if a.session != nil {
		a.session.Stop()
		a.session = nil
	}
	if a.export != nil {
		close(a.export.cancelled)
		a.export = nil
	}
	a.restart = 0
	a.scoreCh = nil
	a.result = nil
	a.loadCh = nil // um carregamento em andamento é descartado
	a.state = screenSelect
}

func (a *App) Draw(screen *ebiten.Image) {
	switch a.state {
	case screenSelect:
		a.sel.Draw(screen)
	case screenLoading:
		a.drawWaiting(screen, "Preparando a música...")
	case screenScoring:
		a.drawWaiting(screen, "Calculando sua nota...")
	case screenExporting:
		a.drawWaiting(screen, "Exportando a música...")
	case screenResult:
		a.result.Draw(screen)
	case screenPlayback:
		a.player.Draw(screen)
	}
}

func (a *App) drawWaiting(screen *ebiten.Image, message string) {
	screen.Fill(ColorBackground)
	drawTextAt(screen, message, a.sel.fonts.Preview, ColorHeader, screenWidth/2, screenHeight/2, text.AlignCenter, text.AlignCenter)
}

func (a *App) Layout(outsideWidth, outsideHeight int) (int, int) {
	return 1280, 720
}

var _ ebiten.Game = (*App)(nil)
