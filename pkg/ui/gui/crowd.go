package gui

import (
	"bytes"
	"embed"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"math/rand/v2"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"rsc.io/qr"

	"pioke/pkg/i18n"
	"pioke/pkg/party"
	"pioke/pkg/song"
)

const (
	// QR code in the right corner, on every screen.
	qrSize = 174
	qrX    = screenWidth - sidePadding - qrSize
	qrTopY = 20

	// Queue screen.
	queueStartY  = 190
	queueRowH    = 46
	queueRows    = 8
	queueRight   = 760
	bigQRSize    = 330
	bigQRX       = screenWidth - sidePadding - bigQRSize
	bigQRY       = 150
	queueButtonY = 600
	queueButtonH = 54

	// autoplayTicks is the wait before the next in the queue starts by itself, for singers to swap.
	autoplayTicks = 15 * 60
	// resultTicks is how long the score stays on screen when there are people waiting.
	resultTicks = 12 * 60

	emojiTicks    = 210 // how long an emoji lasts on screen
	maxOnScreen   = 40
	urlEveryTicks = 300 // how often to check whether the network address changed
)

//go:embed assets/emoji/*.png
var emojiFiles embed.FS

// crowd is the audience taking part on screen from their phones: QR code, queue and emojis.
type crowd struct {
	fonts  *Fonts
	party  *party.Party
	server *party.Server // nil with the option off
	failed bool          // could not open the page

	url      string
	qr       *ebiten.Image
	urlTicks int

	queue    []party.Request // the queue in this frame
	arrived  bool            // the queue stopped being empty in this frame
	selected int
	wait     int  // frames until the next one starts
	held     bool // the person asked to wait

	emojis map[string]*ebiten.Image
	flying []flyingEmoji
}

type flyingEmoji struct {
	party.Reaction
	x, sway float64
	age     int
}

func newCrowd(fonts *Fonts, songs []song.SongMetadata) *crowd {
	c := &crowd{fonts: fonts, party: party.New(songs), emojis: map[string]*ebiten.Image{}}
	for _, e := range party.Emojis {
		data, err := emojiFiles.ReadFile("assets/emoji/" + e.Name + ".png")
		if err != nil {
			panic(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			panic(err)
		}
		c.emojis[e.Name] = ebiten.NewImageFromImage(img)
	}
	return c
}

func (c *crowd) on() bool { return c.server != nil }

// turn switches the phones' page on or off. The queue goes on if it is switched back on.
func (c *crowd) turn(on bool) {
	if on == (c.server != nil) {
		return
	}
	c.failed, c.urlTicks = false, 0
	if !on {
		go c.server.Close() // waits for the requests in progress, so not here in the window loop
		c.server, c.flying = nil, nil
		return
	}
	server, err := party.Serve(c.party)
	if err != nil {
		log.Print(err)
		c.failed = true
		return
	}
	c.server = server
}

// update refreshes the queue, address and emojis; it must be called once per frame.
func (c *crowd) update() {
	if !c.on() {
		c.queue, c.arrived = nil, false
		return
	}
	if c.urlTicks--; c.urlTicks <= 0 {
		c.urlTicks = urlEveryTicks
		c.setURL(c.server.URL())
	}
	c.setQueue(c.party.Queue())
	for _, r := range c.party.TakeReactions() {
		c.launch(r)
	}
	alive := c.flying[:0]
	for _, f := range c.flying {
		if f.age++; f.age < emojiTicks {
			alive = append(alive, f)
		}
	}
	c.flying = alive
}

func (c *crowd) setQueue(queue []party.Request) {
	c.arrived = len(c.queue) == 0 && len(queue) > 0
	c.queue = queue
	c.selected = min(c.selected, max(len(queue)-1, 0))
}

func (c *crowd) launch(r party.Reaction) {
	if len(c.flying) < maxOnScreen {
		c.flying = append(c.flying, flyingEmoji{Reaction: r, x: qrX + rand.Float64()*(qrSize-40), sway: rand.Float64() * 2 * math.Pi})
	}
}

func (c *crowd) setURL(url string) {
	if url == c.url {
		return
	}
	c.url, c.qr = url, nil
	if url == "" {
		return
	}
	// With capital letters only, the code stores the same address in fewer dots, which are bigger.
	// HTTP:// is the same as http://.
	code, err := qr.Encode(strings.ToUpper(url), qr.L)
	if err != nil {
		log.Printf(i18n.T("error creating the QR code: %v"), err)
		return
	}
	const border = 4
	img := image.NewGray(image.Rect(0, 0, code.Size+2*border, code.Size+2*border))
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			if !code.Black(x-border, y-border) {
				img.SetGray(x, y, color.Gray{Y: 255})
			}
		}
	}
	c.qr = ebiten.NewImageFromImage(img)
}

// drawQR draws the code in a square of up to size, with dots of whole pixels so that the camera
// reads it well.
func (c *crowd) drawQR(screen *ebiten.Image, x, y, size int) {
	vector.FillRect(screen, float32(x), float32(y), float32(size), float32(size), color.White, false)
	scale := size / c.qr.Bounds().Dx()
	margin := float64(size-scale*c.qr.Bounds().Dx()) / 2
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(float64(scale), float64(scale))
	op.GeoM.Translate(float64(x)+margin, float64(y)+margin)
	screen.DrawImage(c.qr, op)
}

// drawCorner draws the QR code in the corner and, below it, the first rows of the queue.
func (c *crowd) drawCorner(screen *ebiten.Image, y, rows int) {
	const center = qrX + qrSize/2
	line := func(s string, col color.Color) {
		drawTextAt(screen, truncateToWidth(s, c.fonts.Small, qrSize+20), c.fonts.Small, col, center, float64(y), text.AlignCenter, text.AlignStart)
		y += 22
	}
	switch {
	case c.failed:
		line(i18n.T("Phones: error"), ColorWeak)
		return
	case !c.on():
		return
	case c.qr == nil:
		line(i18n.T("No Wi-Fi network"), ColorProgressText)
		return
	}
	c.drawQR(screen, qrX, y, qrSize)
	y += qrSize + 8
	if len(c.queue) == 0 {
		line(i18n.T("Request your song"), ColorProgressText)
		return
	}
	line(i18n.T("Up next"), ColorProgressText)
	for i, r := range c.queue {
		if i == rows {
			line(i18n.Sprintf("and %d more", len(c.queue)-rows), ColorProgressText)
			return
		}
		line(r.Singer, ColorSung)
		if rows > 1 {
			line(r.Song.Title, ColorHeader)
			y += 6
		}
	}
}

// drawFlying draws the emojis going up the right side.
func (c *crowd) drawFlying(screen *ebiten.Image) {
	for _, f := range c.flying {
		t := float64(f.age) / emojiTicks
		x := f.x + 14*math.Sin(f.sway+t*7)
		y := 640 - 370*t
		alpha := float32(min(1, t*12, (1-t)*3))
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		op.GeoM.Translate(x-12, y-32)
		op.ColorScale.ScaleAlpha(alpha)
		screen.DrawImage(c.emojis[f.Emoji], op)
		if f.From != "" {
			col := color.NRGBA{R: 255, G: 255, B: 255, A: uint8(220 * alpha)}
			drawTextAt(screen, f.From, c.fonts.Small, col, x+20, y+34, text.AlignCenter, text.AlignStart)
		}
	}
}

// queueAction is what the person asked for on the queue screen.
type queueAction int

const (
	queueNone queueAction = iota
	queuePlay
	queueHold
	queueList
	queueRemove
)

// queueButtons are the commands of the queue screen, with the same action as the key.
var queueButtons = []struct {
	action queueAction
	x, w   int
}{{queuePlay, sidePadding, 230}, {queueHold, sidePadding + 242, 220}, {queueList, sidePadding + 474, 226}}

func queueButtonLabel(a queueAction, held bool) string {
	switch a {
	case queuePlay:
		return i18n.T("Enter: start now")
	case queueHold:
		return either(held, i18n.T("Space: resume"), i18n.T("Space: wait"))
	default:
		return i18n.T("Esc: see songs")
	}
}

// open prepares the queue screen, with the countdown to the start.
func (c *crowd) open() { c.wait, c.held, c.selected = autoplayTicks, false, 0 }

// step counts the time of the queue screen, applies act and tells whether it is time to play the
// next one or to go to the song list.
func (c *crowd) step(act queueAction) (play, list bool) {
	if c.arrived {
		c.wait = autoplayTicks
	}
	switch act {
	case queueList:
		return false, true
	case queuePlay:
		return len(c.queue) > 0, false
	case queueHold:
		c.held = !c.held
		c.wait = autoplayTicks
	case queueRemove:
		if len(c.queue) > 0 {
			c.party.Remove(c.queue[c.selected].ID)
			c.setQueue(c.party.Queue())
			c.wait = autoplayTicks
		}
	}
	if c.held || len(c.queue) == 0 {
		return false, false
	}
	c.wait--
	return c.wait <= 0, false
}

func (c *crowd) queueInput() queueAction {
	if inpututil.IsKeyJustPressed(ebiten.KeyUp) {
		c.selected = max(c.selected-1, 0)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyDown) {
		c.selected = min(c.selected+1, max(len(c.queue)-1, 0))
	}
	for key, act := range map[ebiten.Key]queueAction{
		ebiten.KeyEnter: queuePlay, ebiten.KeySpace: queueHold, ebiten.KeyEscape: queueList,
		ebiten.KeyDelete: queueRemove, ebiten.KeyBackspace: queueRemove,
	} {
		if inpututil.IsKeyJustPressed(key) {
			return act
		}
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return c.clickQueue(ebiten.CursorPosition())
	}
	return queueNone
}

// clickQueue selects the clicked row or returns the action of the button at (x, y).
func (c *crowd) clickQueue(x, y int) queueAction {
	if y >= queueButtonY && y < queueButtonY+queueButtonH {
		for _, b := range queueButtons {
			if x >= b.x && x < b.x+b.w {
				return b.action
			}
		}
	}
	if y < queueStartY || x < sidePadding || x >= queueRight {
		return queueNone
	}
	i := (y-queueStartY)/queueRowH + c.firstRow()
	if i >= len(c.queue) || i >= c.firstRow()+queueRows {
		return queueNone
	}
	c.selected = i
	if x >= queueRight-queueRowH {
		return queueRemove
	}
	return queueNone
}

func (c *crowd) firstRow() int { return max(c.selected-queueRows+1, 0) }

func (c *crowd) drawQueue(screen *ebiten.Image) {
	screen.Fill(ColorBackground)
	left := func(s string, face *text.GoTextFace, col color.Color, x, y, w float64) {
		drawTextAt(screen, truncateToWidth(s, face, w), face, col, x, y, text.AlignStart, text.AlignCenter)
	}
	const width = queueRight - sidePadding

	if len(c.queue) == 0 {
		left(i18n.T("Who sings next?"), c.fonts.Line, ColorSung, sidePadding, 80, width)
		left(i18n.T("Request a song from your phone, with the code on the right."), c.fonts.Preview, ColorHeader, sidePadding, 150, width)
	} else {
		next := c.queue[0]
		left(i18n.Sprintf("Next: %s", next.Singer), c.fonts.Line, ColorCurrent, sidePadding, 70, width)
		status := i18n.T("Starts whenever you want")
		if !c.held {
			status = i18n.Sprintf("Starts in %d s", (c.wait+59)/60)
		}
		left(status, c.fonts.Preview, ColorHeader, sidePadding, 130, width)
	}

	first := c.firstRow()
	for i := first; i < min(len(c.queue), first+queueRows); i++ {
		r, y := c.queue[i], queueStartY+(i-first)*queueRowH
		col := color.Color(ColorHeader)
		if i == c.selected {
			vector.FillRect(screen, sidePadding, float32(y), width, queueRowH-4, ColorOptionBG, false)
			drawTextAt(screen, "×", c.fonts.Preview, ColorSung, queueRight-queueRowH/2, float64(y)+(queueRowH-4)/2, text.AlignCenter, text.AlignCenter)
			col = ColorSung
		}
		middle := float64(y) + (queueRowH-4)/2
		left(r.Singer, c.fonts.Header, ColorCurrent, sidePadding+optionPadding, middle, 180)
		left(buildSongLabel(r.Song), c.fonts.Header, col, sidePadding+210, middle, width-210-queueRowH-8)
	}

	for _, b := range queueButtons {
		vector.FillRect(screen, float32(b.x), queueButtonY, float32(b.w), queueButtonH, ColorOptionBG, false)
		col := ColorSung
		if b.action != queueList && len(c.queue) == 0 {
			col = ColorUpcoming
		}
		drawTextAt(screen, queueButtonLabel(b.action, c.held), c.fonts.Header, col, float64(b.x+b.w/2), queueButtonY+queueButtonH/2, text.AlignCenter, text.AlignCenter)
	}
	if len(c.queue) > 0 {
		left(i18n.T("↑ ↓ choose   Delete remove from the queue"), c.fonts.Small, ColorProgressText, sidePadding, 680, width)
	}

	const center = bigQRX + bigQRSize/2
	if c.qr == nil {
		drawTextAt(screen, i18n.T("This computer is not on any network."), c.fonts.Small, ColorProgressText, center, bigQRY+40, text.AlignCenter, text.AlignStart)
		return
	}
	c.drawQR(screen, bigQRX, bigQRY, bigQRSize)
	drawTextAt(screen, c.url, c.fonts.Header, ColorSung, center, bigQRY+bigQRSize+30, text.AlignCenter, text.AlignCenter)
	drawTextAt(screen, i18n.T("on the same Wi-Fi as this computer"), c.fonts.Small, ColorProgressText, center, bigQRY+bigQRSize+60, text.AlignCenter, text.AlignCenter)
}
