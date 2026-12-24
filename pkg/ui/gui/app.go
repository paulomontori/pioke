package gui

import (
	"context"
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

	"pioke/pkg/audio"
	"pioke/pkg/model"
	"pioke/pkg/party"
	"pioke/pkg/playback"
	"pioke/pkg/profile"
	"pioke/pkg/scoring"
	"pioke/pkg/song"
	"pioke/pkg/synth"
	"pioke/pkg/voice"
)

type screenState int

const (
	screenSelect screenState = iota
	screenLoading
	screenPlayback
	screenScoring
	screenExporting
	screenResult
	screenQueue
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

	loadCh     <-chan loadedSong
	cancelLoad context.CancelFunc // nil fora da tela de carregamento
	preset     scoring.ScoringPreset
	scoreCh    <-chan scoring.Result
	result     *ResultScreen

	exportDir string
	volume    int        // volume da reprodução, de 0 a 100
	export    *exportJob // nil fora da tela de exportação

	profile  *profile.Profile
	given    map[string]bool // flags da linha de comando, que valem mais que as preferências salvas
	songFile string          // música tocando
	ticks    int
	restart  int // quadros até a música recomeçar com o novo tom ou velocidade; 0 = nada a fazer

	session *playback.Session // nil fora da tela de reprodução

	menu    Menu
	menuHad bool          // o menu ficou com o teclado e o mouse deste quadro, mesmo que tenha se fechado nele
	outputs chan []string // nomes das saídas de som, procuradas em segundo plano
	voice   *voiceReturn
	applied Settings // as do quadro anterior
	videos  videoWall

	crowd        *crowd
	singer       string  // quem pediu a música tocando pelo celular
	audienceOnly bool    // o resultado na tela é só o do público, e sai sozinho
	songSpeed    int     // velocidade em que a música tocou, em porcentagem
	kept         *[2]int // tom e velocidade da tela, enquanto toca um pedido de celular, que tem os seus
	resultTicks  int     // há quantos quadros o resultado está na tela
}

// loadedSong é o resultado de carregar uma música em segundo plano, já com som bastante para começar.
type loadedSong struct {
	song  *model.Karaoke
	sound *synth.Stream
	opts  playback.Options
	err   error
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
		voice:   newVoiceReturn(),
		outputs: make(chan []string, 1),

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
	settings := Settings{
		Timbre: a.opts.Timbre,
		Record: a.opts.Record,
		Guide:  guideVolume(a.opts),
		Preset: a.preset,

		Transpose: a.opts.Transpose,
		Speed:     a.opts.Speed,

		LyricsOnly: a.profile.Preferences != nil && a.profile.Preferences.LyricsOnly,
		ByArtist:   a.profile.Preferences != nil && a.profile.Preferences.ByArtist,
		Party:      a.profile.Preferences == nil || !a.profile.Preferences.PartyOff,
		Videos:     a.profile.Preferences == nil || !a.profile.Preferences.VideosOff,
	}
	if p := a.profile.Preferences; p != nil {
		settings.Waves = p.Waves
		settings.Effect, _ = voice.ParseEffect(p.Effect)
		settings.VoiceVolume = min(max(p.VoiceVolume, 0), maxVoiceVolume)
		settings.VoiceOutput = p.VoiceOutput
	}
	a.sel = NewSelectScreen(items, settings)
	a.sel.best = a.profile.Best
	a.crowd = newCrowd(a.sel.fonts, items)
	a.crowd.turn(a.sel.Settings().Party)

	err = ebiten.RunGame(a)
	// Fechar a janela no meio de uma música também precisa encerrar a reprodução: é isso que
	// salva a gravação do microfone em andamento.
	a.backToSelect()
	a.crowd.turn(false)
	a.voice.close()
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
		LyricsOnly: s.LyricsOnly, ByArtist: s.ByArtist, PartyOff: !s.Party, VideosOff: !s.Videos, Waves: s.Waves,
		Effect: string(s.Effect), VoiceVolume: s.VoiceVolume, VoiceOutput: s.VoiceOutput,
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
	a.crowd.update()
	a.applySettings()
	a.updateVideos()
	a.menuHad = a.menu.open
	if a.menu.open {
		a.updateMenu()
	} else if inpututil.IsKeyJustPressed(ebiten.KeyF1) && (a.state == screenSelect || a.state == screenQueue) {
		a.openMenu()
		a.menuHad = true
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
	case screenQueue:
		a.updateQueue()
	case screenResult:
		a.resultTicks++
		if a.crowd.on() {
			a.result.audience = a.crowd.party.Audience()
		}
		nextSinger := (len(a.crowd.queue) > 0 || a.audienceOnly) && a.resultTicks >= resultTicks
		if nextSinger || inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyEscape) || inpututil.IsKeyJustPressed(ebiten.KeySpace) ||
			inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
			a.backHome()
		}
	}
	return nil
}

// applySettings leva as escolhas atuais ao que já está funcionando.
func (a *App) applySettings() {
	select {
	case outputs := <-a.outputs:
		a.sel.settings.Outputs = outputs
	default:
	}
	s := a.sel.Settings()
	a.voice.apply(s, a.applied)
	a.applied = s
	a.player.SetLane(laneStyle{waves: s.Waves, inTune: s.Preset.InTuneCents() / 100})

	var song *model.Karaoke
	pos, paused, _ := a.player.now()
	if a.session != nil {
		song = a.session.Song()
		a.crowd.party.SetStatus(party.Status{Paused: paused, Tone: s.Transpose, Speed: s.Speed})
	}
	a.voice.follow(song, pos)

	if s.Party != a.crowd.on() && !(s.Party && a.crowd.failed) {
		a.crowd.turn(s.Party)
	} else if !s.Party {
		a.crowd.failed = false
	}
}

func (a *App) updateVideos() {
	on := a.applied.Party && a.applied.Videos
	a.crowd.party.AllowVideos(on)
	if !on || inpututil.IsKeyJustPressed(ebiten.KeyDelete) && a.state != screenQueue {
		a.videos.skip()
	}
	a.videos.update(a.crowd.party.NextVideo)
}

func (a *App) openMenu() {
	a.menu.show(a.sel.Settings())
	go func() {
		select {
		case a.outputs <- audio.Outputs():
		default: // já há uma lista esperando
		}
	}()
}

// updateMenu trata o teclado e o mouse com o menu aberto. A música continua, para ouvir o efeito na voz; o
// que só vale recomeçando fica para quando o menu fecha.
func (a *App) updateMenu() {
	a.menu.alert = ""
	if a.voice.failed {
		a.menu.alert = "Não consegui ligar o retorno da voz. Confira o microfone e a saída."
	}
	a.menu.update(a.sel.setOption)
	if a.menu.open {
		return
	}
	a.savePreferences()
	if a.state == screenPlayback && a.sel.Settings().needsRestart(a.menu.before) {
		a.player.ShowMessage("A música vai recomeçar")
		a.restart = restartDelayTicks
	}
}

func (a *App) updateSelect() {
	act := actionNone
	if !a.menuHad {
		act = a.sel.Update()
	}
	switch act {
	case actionMenu:
		a.openMenu()
	case actionPlay:
		a.play(party.Request{Song: *a.sel.Confirm()})
	case actionExport:
		a.startExport(*a.sel.Confirm())
	case actionQueue:
		a.openQueue()
	}
	// O primeiro pedido chama a fila, menos se alguém está no meio de uma busca ou das configurações.
	if a.state == screenSelect && !a.menu.open && a.crowd.arrived && a.sel.query == "" {
		a.openQueue()
	}
}

// play começa uma música escolhida na tela ou, com cantor, pedida pelo celular.
func (a *App) play(r party.Request) {
	a.singer = r.Singer
	if r.Singer != "" {
		// O tom de quem cantou antes não serve para esta pessoa, que muda o dela pelo celular.
		a.kept = &[2]int{a.sel.settings.Transpose, a.sel.settings.Speed}
		a.sel.settings.Transpose, a.sel.settings.Speed = 0, 100
	}
	a.crowd.party.SetPlaying(r)
	a.startLoading(r.Song.FilePath)
}

func (a *App) openQueue() {
	a.crowd.open()
	a.state = screenQueue
}

func (a *App) updateQueue() {
	act := queueNone
	if !a.menuHad {
		act = a.crowd.queueInput()
	}
	if slices.Contains(a.crowd.party.TakeCommands(), party.Start) {
		act = queuePlay
	}
	play, list := a.crowd.step(act)
	if list {
		a.state = screenSelect
		return
	}
	if play {
		if r, ok := a.crowd.party.Next(); ok {
			a.play(r)
		}
	}
}

// backHome encerra o que está na tela e volta para a fila, se há celulares participando, ou para a lista.
func (a *App) backHome() {
	a.backToSelect()
	a.crowd.party.CloseVoting()
	if a.crowd.on() && len(a.crowd.queue) > 0 {
		a.openQueue()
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

// startLoading carrega a música e gera o começo do som fora do loop do Ebiten, para não congelar a janela. O
// resto do som é gerado enquanto ela toca.
func (a *App) startLoading(filePath string) {
	opts := a.sel.Settings().apply(a.opts)
	opts.SongFile = filePath
	opts.LeadIn = true
	a.songFile, a.songSpeed = filePath, opts.Speed
	a.menu.open = false
	a.savePreferences() // já aqui, para não perder se o programa for encerrado à força
	// Com buffer: se a pessoa cancelar, ninguém lê o resultado e a goroutine ainda termina.
	ch := make(chan loadedSong, 1)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		s, err := a.library.GetSong(filePath)
		if err != nil {
			ch <- loadedSong{opts: opts, err: err}
			return
		}
		s = opts.Arrange(s)
		sound := playback.Stream(s, opts)
		stop := context.AfterFunc(ctx, sound.Cancel)
		if sound.WaitPlayable() && stop() {
			ch <- loadedSong{song: s, sound: sound, opts: opts}
		}
	}()
	a.loadCh, a.cancelLoad = ch, cancel
	a.state = screenLoading
}

func (a *App) updateLoading() {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		a.backHome()
		return
	}

	select {
	case loaded := <-a.loadCh:
		if loaded.err != nil {
			log.Printf("erro ao carregar música %s: %v", loaded.opts.SongFile, loaded.err)
			a.backHome()
			return
		}
		a.player.DisplayHeader(loaded.song)
		a.session = playback.Start(loaded.song, a.player, loaded.sound, loaded.opts)
		a.session.SetVolume(a.volume)
		switch {
		case !a.session.HasMic():
		case playback.Scorable(loaded.song):
			a.player.ShowNotes()
		default:
			a.player.ShowMessage("Música sem letra ou sem melodia conhecida: grava sua voz, mas não vale nota")
		}
		a.loadCh, a.cancelLoad = nil, nil
		a.state = screenPlayback
	default:
	}
}

// phoneControls são os comandos do celular de quem canta, iguais aos do teclado.
var phoneControls = map[party.Command]control{
	party.ToneUp: controlToneUp, party.ToneDown: controlToneDown, party.Faster: controlFaster, party.Slower: controlSlower,
	party.Skip: controlSkip,
}

// playbackControls retorna o que foi pedido neste quadro, no computador ou pelo celular.
func (a *App) playbackControls() []control {
	var out []control
	if !a.menuHad {
		out = a.player.pressedControls()
	}
	for _, c := range a.crowd.party.TakeCommands() {
		if pressed, ok := phoneControls[c]; ok {
			out = append(out, pressed)
			continue
		}
		// O celular mostra a música com um pequeno atraso: pausar o que já parou não pode continuar.
		_, paused, countdown := a.player.now()
		if c == party.Pause && !paused || c == party.Resume && paused && countdown == 0 {
			out = append(out, controlPause)
		}
	}
	return out
}

func (a *App) updatePlayback() {
	for _, c := range a.playbackControls() {
		switch c {
		case controlSkip:
			a.skipSong()
			return
		case controlMenu:
			a.openMenu()
		case controlEffect:
			a.player.ShowMessage(a.sel.changeOption(optionEffect, 1))
		case controlStop:
			a.finishSong()
			return
		case controlPause:
			a.session.TogglePause()
		case controlVolumeUp:
			a.changeVolume(volumeStep)
		case controlVolumeDown:
			a.changeVolume(-volumeStep)
		case controlToneUp:
			a.changeAndRestart(optionTone, 1)
		case controlToneDown:
			a.changeAndRestart(optionTone, -1)
		case controlFaster:
			a.changeAndRestart(optionSpeed, 1)
		case controlSlower:
			a.changeAndRestart(optionSpeed, -1)
		}
	}

	// Reconhecer a nota custa algum processamento, então não a cada quadro.
	const voiceEveryTicks = 4
	if a.ticks++; a.ticks%voiceEveryTicks == 0 {
		if freq, ok := a.session.VoicePitch(); ok {
			a.player.AddVoice(freq)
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

// changeAndRestart muda o tom ou a velocidade e agenda o recomeço da música (ver restartDelayTicks).
func (a *App) changeAndRestart(option string, step int) {
	a.player.ShowMessage(a.sel.changeOption(option, step) + " (a música vai recomeçar)")
	a.restart = restartDelayTicks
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

// skipSong desiste da música, sem nota, e começa a próxima da fila ou, sem ninguém nela, volta para a lista.
func (a *App) skipSong() {
	a.menu.open = false
	a.session.Discard()
	a.session = nil
	a.backToSelect()
	a.crowd.party.CloseVoting()
	if !a.crowd.on() {
		return
	}
	if r, ok := a.crowd.party.Next(); ok {
		a.play(r)
	}
}

// finishSong encerra a música, que tocou até o fim ou foi interrompida, e, se o canto foi gravado,
// começa a calcular a nota do que foi cantado. Com celulares na plateia, a nota deles aparece mesmo sem a do
// PioKe.
func (a *App) finishSong() {
	a.menu.open = false
	session := a.session
	sungMS, _, _ := a.player.now()
	a.backToSelect()
	settings := a.sel.Settings()
	a.result = NewResultScreen(a.sel.fonts, session.Song().Title)
	if a.crowd.on() {
		a.result.audience = a.crowd.party.Audience()
	}
	if settings.Record && session.HasSinging() {
		recording := session.Recording()
		if recording == nil {
			a.result.SetMessage("Não consegui gravar sua voz", "Confira se há um microfone ligado e se o PioKe pode usá-lo.")
			a.state = screenResult
			return
		}
		preset := settings.Preset
		ch := make(chan scoring.Result, 1) // com buffer, pelo mesmo motivo de startLoading
		go func() { ch <- recording.Score(preset) }()
		a.scoreCh = ch
		a.result.SetPartial(recording.StoppedAtMS, recording.Song.DurationMS)
		a.state = screenScoring
		return
	}
	// Quem desiste logo no começo não precisa de votação.
	const enoughMS = 30_000
	if a.result.audience.Votes > 0 || a.result.hasAudience() && sungMS >= min(enoughMS, session.Song().DurationMS/2) {
		a.result.SetMessage("E aí, plateia?", "A nota do público aparece aqui.")
		a.audienceOnly = true
		a.state = screenResult
		return
	}
	a.backHome()
}

func (a *App) updateScoring() {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		a.backHome()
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
	if a.result.partial != "" || a.songSpeed < 100 || result.Verdict() != scoring.VerdictOK {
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
	a.result, a.resultTicks, a.audienceOnly = nil, 0, false
	a.singer = ""
	if a.kept != nil {
		a.sel.settings.Transpose, a.sel.settings.Speed = a.kept[0], a.kept[1]
		a.kept = nil
	}
	if a.crowd != nil {
		a.crowd.party.SetIdle()
	}
	if a.cancelLoad != nil {
		a.cancelLoad()
		select {
		case loaded := <-a.loadCh: // ficou pronta neste instante
			if loaded.sound != nil {
				loaded.sound.Cancel()
			}
		default:
		}
	}
	a.loadCh, a.cancelLoad = nil, nil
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
		if a.singer != "" {
			drawTextAt(screen, "Canta: "+a.singer, a.sel.fonts.Preview, ColorCurrent, sidePadding, 50, text.AlignStart, text.AlignStart)
		}
	case screenQueue:
		a.crowd.drawQueue(screen)
	}
	switch a.state {
	case screenSelect:
		a.crowd.drawCorner(screen, selectListStartY, 5)
	case screenQueue: // já tem o código grande
	default:
		a.crowd.drawCorner(screen, qrTopY, 1)
	}
	a.videos.draw(screen, a.sel.fonts, a.state != screenPlayback)
	a.crowd.drawFlying(screen)
	if a.menu.open {
		a.menu.draw(screen, a.sel.fonts, a.sel.Settings())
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
