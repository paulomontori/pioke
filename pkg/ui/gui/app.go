package gui

import (
	"context"
	"errors"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"pioke/pkg/audio"
	"pioke/pkg/i18n"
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

// App is the entry point of the GUI: it holds the song library, the selection screen and the
// playback screen (reusing GUIRenderer), and switches between them as the person picks a song or
// goes back to the list.
type App struct {
	library *song.Library
	sel     *SelectScreen
	player  *GUIRenderer
	state   screenState

	// Initial values, from the command line; the selection screen can change them.
	opts playback.Options

	loadCh     <-chan loadedSong
	cancelLoad context.CancelFunc // nil outside the loading screen
	preset     scoring.ScoringPreset
	scoreCh    <-chan scoring.Result
	result     *ResultScreen

	exportDir string
	volume    int        // playback volume, from 0 to 100
	export    *exportJob // nil outside the export screen

	profile  *profile.Profile
	given    map[string]bool // command line flags, which outweigh the saved preferences
	songFile string          // song being played
	ticks    int
	restart  int // frames until the song restarts with the new key or speed; 0 = nothing to do

	session *playback.Session // nil outside the playback screen

	menu    Menu
	menuHad bool          // the menu had this frame's keyboard and mouse, even if it closed during it
	outputs chan []string // names of the sound outputs, looked up in the background
	voice   *voiceReturn
	applied Settings // the previous frame's
	videos  videoWall

	crowd        *crowd
	singer       string  // who asked for the current song from a phone
	audienceOnly bool    // the result on screen is only the audience's, and leaves by itself
	songSpeed    int     // speed the song was played at, as a percentage
	kept         *[2]int // the screen's key and speed, while a phone request plays, which has its own
	resultTicks  int     // how many frames the result has been on screen
}

// loadedSong is the result of loading a song in the background, with enough sound to start.
type loadedSong struct {
	song  *model.Karaoke
	sound *synth.Stream
	opts  playback.Options
	err   error
}

// exportJob is an export in the background.
type exportJob struct {
	title     string
	cancelled chan struct{}     // closed when the person gives up
	done      chan exportResult // buffered, for the same reason as in startLoading
}

type exportResult struct {
	path string
	err  error
}

// NewApp creates the GUI application, which scans songsDir for songs when Run is called. given
// tells which flags the person passed.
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

// Run sets up the window, scans the song library and blocks running the Ebiten loop until the
// window is closed.
func (a *App) Run() error {
	ebiten.SetWindowSize(1280, 720)
	ebiten.SetWindowTitle("PioKe - Karaoke Player")
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)

	items, err := a.library.Scan()
	if err != nil {
		log.Printf(i18n.T("warning: error scanning the song library: %v"), err)
	}
	a.profile, err = profile.Load(filepath.Join(filepath.Dir(a.exportDir), profile.FileName))
	if err != nil {
		log.Printf(i18n.T("warning: %v"), err)
	}
	a.usePreferences()
	settings := Settings{
		Timbre: a.opts.Timbre,
		Record: a.opts.Record,
		Guide:  guideVolume(a.opts),
		Preset: a.preset,

		Transpose: a.opts.Transpose,
		Speed:     a.opts.Speed,

		Language: i18n.Current(),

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
	// Closing the window in the middle of a song also has to end the playback: that is what saves
	// the microphone recording in progress.
	a.backToSelect()
	a.crowd.turn(false)
	a.voice.close()
	a.savePreferences()
	return err
}

// usePreferences applies what was saved last time, except what came from the command line.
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
	if lang, err := i18n.Parse(p.Language); err == nil && !a.given["lang"] {
		i18n.Set(lang)
	}
	a.volume = min(max(p.Volume, 0), 100)
}

func (a *App) savePreferences() {
	s := a.sel.Settings()
	a.profile.Preferences = &profile.Preferences{
		Timbre: string(s.Timbre), GuideVolume: s.Guide, Record: s.Record, Level: s.Preset.Name, Volume: a.volume,
		LyricsOnly: s.LyricsOnly, ByArtist: s.ByArtist, PartyOff: !s.Party, VideosOff: !s.Videos, Waves: s.Waves,
		Effect: string(s.Effect), VoiceVolume: s.VoiceVolume, VoiceOutput: s.VoiceOutput, Language: string(s.Language),
	}
	if err := a.profile.Save(); err != nil {
		log.Printf(i18n.T("warning: %v"), err)
	}
}

// guideVolume returns the guide melody volume asked for in opts, from 0 to 100.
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
	// Only at the moment the key goes down: holding F11 must not toggle on every frame.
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

// applySettings takes the current choices to what is already running.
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
		default: // there is already a list waiting
		}
	}()
}

// updateMenu handles the keyboard and mouse with the menu open. The song goes on, so the voice
// effect can be heard; what only takes effect on a restart waits for the menu to close.
func (a *App) updateMenu() {
	a.menu.alert = ""
	if a.voice.failed {
		a.menu.alert = i18n.T("Could not play your voice back. Check the microphone and the output.")
	}
	a.menu.update(a.sel.setOption)
	if a.menu.open {
		return
	}
	a.savePreferences()
	if a.state == screenPlayback && a.sel.Settings().needsRestart(a.menu.before) {
		a.player.ShowMessage(i18n.T("The song is going to restart"))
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
	// The first request brings up the queue, unless someone is in the middle of a search or in the
	// settings.
	if a.state == screenSelect && !a.menu.open && a.crowd.arrived && a.sel.query == "" {
		a.openQueue()
	}
}

// play starts a song picked on screen or, with a singer, asked for from a phone.
func (a *App) play(r party.Request) {
	a.singer = r.Singer
	if r.Singer != "" {
		// The previous singer's key is no use to this person, who changes their own from the phone.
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

// backHome ends what is on screen and goes back to the queue, if there are phones taking part, or
// to the list.
func (a *App) backHome() {
	a.backToSelect()
	a.crowd.party.CloseVoting()
	if a.crowd.on() && len(a.crowd.queue) > 0 {
		a.openQueue()
	}
}

// startExport saves the song as MP3, with the options chosen on screen, outside the Ebiten loop.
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

var errCancelled = i18n.Error("export cancelled")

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
			log.Printf(i18n.T("error exporting %s: %v"), a.export.title, r.err)
			a.result.SetMessage(i18n.T("Could not export"), i18n.Sprintf("Check the disk space and that PioKe can write to the folder %s.", a.exportDir))
		} else {
			a.result.SetMessage(i18n.T("Song exported"), i18n.Sprintf("It is in %s, next to the songs folder.", r.path))
		}
		a.export = nil
		a.state = screenResult
	default:
	}
}

// startLoading loads the song and generates the start of the sound outside the Ebiten loop, so as
// not to freeze the window. The rest of the sound is generated while it plays.
func (a *App) startLoading(filePath string) {
	opts := a.sel.Settings().apply(a.opts)
	opts.SongFile = filePath
	opts.LeadIn = true
	a.songFile, a.songSpeed = filePath, opts.Speed
	a.menu.open = false
	a.savePreferences() // already here, so it is not lost if the program is killed
	// Buffered: if the person cancels, nobody reads the result and the goroutine still ends.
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
			log.Printf(i18n.T("error loading the song %s: %v"), loaded.opts.SongFile, loaded.err)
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
			a.player.ShowMessage(i18n.T("No lyrics or no known melody: your voice is recorded, but not scored"))
		}
		a.loadCh, a.cancelLoad = nil, nil
		a.state = screenPlayback
	default:
	}
}

// phoneControls are the commands from the singer's phone, the same as the keyboard's.
var phoneControls = map[party.Command]control{
	party.ToneUp: controlToneUp, party.ToneDown: controlToneDown, party.Faster: controlFaster, party.Slower: controlSlower,
	party.Skip: controlSkip,
}

// playbackControls returns what was asked for in this frame, on the computer or from the phone.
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
		// The phone shows the song with a small delay: pausing what has already stopped must not
		// resume it.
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

	// Recognizing the note takes some processing, so not on every frame.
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

// changeAndRestart changes the key or speed and schedules the restart of the song (see
// restartDelayTicks).
func (a *App) changeAndRestart(option string, step int) {
	a.player.ShowMessage(a.sel.changeOption(option, step) + i18n.T(" (the song is going to restart)"))
	a.restart = restartDelayTicks
}

// restartDelayTicks is the wait (about 1s) for the person to finish choosing the key or speed
// before the song restarts.
const restartDelayTicks = 60

// restartSong restarts the song with the current options. What was already sung, in another key or
// at another speed, is not scored.
func (a *App) restartSong() {
	a.session.Discard()
	a.session = nil
	a.startLoading(a.songFile)
}

const volumeStep = 10

func (a *App) changeVolume(delta int) {
	a.volume = min(max(a.volume+delta, 0), 100)
	a.session.SetVolume(a.volume)
	a.player.ShowMessage(i18n.Sprintf("Volume %d%%", a.volume))
}

// skipSong gives up the song, without a score, and starts the next one in the queue or, with nobody in it,
// goes back to the list.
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

// finishSong ends the song, which played to the end or was interrupted, and, if the singing was
// recorded, starts working out the score of what was sung. With phones in the audience, their score
// appears even without PioKe's.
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
			a.result.SetMessage(i18n.T("Could not record your voice"), i18n.T("Check that a microphone is on and that PioKe is allowed to use it."))
			a.state = screenResult
			return
		}
		preset := settings.Preset
		ch := make(chan scoring.Result, 1) // buffered, for the same reason as in startLoading
		go func() { ch <- recording.Score(preset) }()
		a.scoreCh = ch
		a.result.SetPartial(recording.StoppedAtMS, recording.Song.DurationMS)
		a.state = screenScoring
		return
	}
	// Someone who gives up right at the start does not need a vote.
	const enoughMS = 30_000
	if a.result.audience.Votes > 0 || a.result.hasAudience() && sungMS >= min(enoughMS, session.Song().DurationMS/2) {
		a.result.SetMessage(i18n.T("What do you say, audience?"), i18n.T("The audience's score appears here."))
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

// updateRecord keeps the score if it is a record. A song that was interrupted or slower than the
// original does not count.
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

// backToSelect stops the current playback (if any) and goes back to the selection screen.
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
		case loaded := <-a.loadCh: // it got ready at this very moment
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
		a.drawWaiting(screen, i18n.T("Getting the song ready..."))
	case screenScoring:
		a.drawWaiting(screen, i18n.T("Working out your score..."))
	case screenExporting:
		a.drawWaiting(screen, i18n.T("Exporting the song..."))
	case screenResult:
		a.result.Draw(screen)
	case screenPlayback:
		a.player.Draw(screen)
		if a.singer != "" {
			drawTextAt(screen, i18n.Sprintf("Singing: %s", a.singer), a.sel.fonts.Preview, ColorCurrent, sidePadding, 50, text.AlignStart, text.AlignStart)
		}
	case screenQueue:
		a.crowd.drawQueue(screen)
	}
	switch a.state {
	case screenSelect:
		a.crowd.drawCorner(screen, selectListStartY, 5)
	case screenQueue: // already has the big code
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
