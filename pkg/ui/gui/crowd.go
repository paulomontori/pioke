package gui

import (
	"bytes"
	"embed"
	"fmt"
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

	"pioke/pkg/party"
	"pioke/pkg/song"
)

const (
	// QR code no canto direito, em todas as telas.
	qrSize = 174
	qrX    = screenWidth - sidePadding - qrSize
	qrTopY = 20

	// Tela da fila.
	queueStartY  = 190
	queueRowH    = 46
	queueRows    = 8
	queueRight   = 760
	bigQRSize    = 330
	bigQRX       = screenWidth - sidePadding - bigQRSize
	bigQRY       = 150
	queueButtonY = 600
	queueButtonH = 54

	// autoplayTicks é a espera antes de a próxima da fila começar sozinha, para a troca de cantor.
	autoplayTicks = 15 * 60
	// resultTicks é quanto a nota fica na tela quando há gente esperando.
	resultTicks = 12 * 60

	emojiTicks    = 210 // quanto dura um emoji na tela
	maxOnScreen   = 40
	urlEveryTicks = 300 // de quanto em quanto confere se o endereço na rede mudou
)

//go:embed assets/emoji/*.png
var emojiFiles embed.FS

// crowd é a participação da plateia pelos celulares na tela: QR code, fila e emojis.
type crowd struct {
	fonts  *Fonts
	party  *party.Party
	server *party.Server // nil com a opção desligada
	failed bool          // não conseguiu abrir a página

	url      string
	qr       *ebiten.Image
	urlTicks int

	queue    []party.Request // a fila neste quadro
	arrived  bool            // a fila deixou de estar vazia neste quadro
	selected int
	wait     int  // quadros até a próxima começar
	held     bool // a pessoa pediu para esperar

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

// turn liga ou desliga a página dos celulares. A fila continua se ela for religada.
func (c *crowd) turn(on bool) {
	if on == (c.server != nil) {
		return
	}
	c.failed, c.urlTicks = false, 0
	if !on {
		go c.server.Close() // espera os pedidos em andamento, então não aqui no loop da janela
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

// update atualiza fila, endereço e emojis; deve ser chamado uma vez por quadro.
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
	// Só com maiúsculas o código guarda o mesmo endereço em menos pontos, que ficam maiores. HTTP:// vale o
	// mesmo que http://.
	code, err := qr.Encode(strings.ToUpper(url), qr.L)
	if err != nil {
		log.Printf("erro ao criar o QR code: %v", err)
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

// drawQR desenha o código em um quadrado de até size, com pontos de tamanho inteiro para a câmera ler bem.
func (c *crowd) drawQR(screen *ebiten.Image, x, y, size int) {
	vector.FillRect(screen, float32(x), float32(y), float32(size), float32(size), color.White, false)
	scale := size / c.qr.Bounds().Dx()
	margin := float64(size-scale*c.qr.Bounds().Dx()) / 2
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(float64(scale), float64(scale))
	op.GeoM.Translate(float64(x)+margin, float64(y)+margin)
	screen.DrawImage(c.qr, op)
}

// drawCorner desenha o QR code no canto e, embaixo, os rows primeiros da fila.
func (c *crowd) drawCorner(screen *ebiten.Image, y, rows int) {
	const center = qrX + qrSize/2
	line := func(s string, col color.Color) {
		drawTextAt(screen, truncateToWidth(s, c.fonts.Small, qrSize+20), c.fonts.Small, col, center, float64(y), text.AlignCenter, text.AlignStart)
		y += 22
	}
	switch {
	case c.failed:
		line("Celulares: erro", ColorWeak)
		return
	case !c.on():
		return
	case c.qr == nil:
		line("Sem rede Wi-Fi", ColorProgressText)
		return
	}
	c.drawQR(screen, qrX, y, qrSize)
	y += qrSize + 8
	if len(c.queue) == 0 {
		line("Peça sua música", ColorProgressText)
		return
	}
	line("A seguir", ColorProgressText)
	for i, r := range c.queue {
		if i == rows {
			line(fmt.Sprintf("e mais %d", len(c.queue)-rows), ColorProgressText)
			return
		}
		line(r.Singer, ColorSung)
		if rows > 1 {
			line(r.Song.Title, ColorHeader)
			y += 6
		}
	}
}

// drawFlying desenha os emojis subindo pelo lado direito.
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

// queueAction é o que a pessoa pediu na tela da fila.
type queueAction int

const (
	queueNone queueAction = iota
	queuePlay
	queueHold
	queueList
	queueRemove
)

// queueButtons são os comandos da tela da fila, com a mesma ação da tecla.
var queueButtons = []struct {
	action queueAction
	x, w   int
}{{queuePlay, sidePadding, 230}, {queueHold, sidePadding + 242, 220}, {queueList, sidePadding + 474, 226}}

func queueButtonLabel(a queueAction, held bool) string {
	switch a {
	case queuePlay:
		return "Enter: começar já"
	case queueHold:
		return either(held, "Espaço: continuar", "Espaço: esperar")
	default:
		return "Esc: ver músicas"
	}
}

// open prepara a tela da fila, com a contagem do começo.
func (c *crowd) open() { c.wait, c.held, c.selected = autoplayTicks, false, 0 }

// step conta o tempo da tela da fila, aplica act e informa se é hora de tocar a próxima ou de ir para a
// lista de músicas.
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

// clickQueue seleciona a linha clicada ou retorna a ação do botão em (x, y).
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
		left("Quem canta agora?", c.fonts.Line, ColorSung, sidePadding, 80, width)
		left("Peça uma música pelo celular, com o código ao lado.", c.fonts.Preview, ColorHeader, sidePadding, 150, width)
	} else {
		next := c.queue[0]
		left("Próximo: "+next.Singer, c.fonts.Line, ColorCurrent, sidePadding, 70, width)
		status := "Começa quando você quiser"
		if !c.held {
			status = fmt.Sprintf("Começa em %d s", (c.wait+59)/60)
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
		left("↑ ↓ escolher   Delete tirar da fila", c.fonts.Small, ColorProgressText, sidePadding, 680, width)
	}

	const center = bigQRX + bigQRSize/2
	if c.qr == nil {
		drawTextAt(screen, "Este computador não está em nenhuma rede.", c.fonts.Small, ColorProgressText, center, bigQRY+40, text.AlignCenter, text.AlignStart)
		return
	}
	c.drawQR(screen, bigQRX, bigQRY, bigQRSize)
	drawTextAt(screen, c.url, c.fonts.Header, ColorSung, center, bigQRY+bigQRSize+30, text.AlignCenter, text.AlignCenter)
	drawTextAt(screen, "no mesmo Wi-Fi deste computador", c.fonts.Small, ColorProgressText, center, bigQRY+bigQRSize+60, text.AlignCenter, text.AlignCenter)
}
