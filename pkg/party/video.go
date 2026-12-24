package party

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"time"
)

// Os vídeos chegam já cortados e convertidos pelo celular em uma sequência de fotos JPEG, cada uma depois do
// seu tamanho em 4 bytes. Assim o PioKe não precisa entender os formatos de vídeo de cada aparelho.
const (
	maxVideoSeconds = 4
	videoFPS        = 12
	maxVideoFrames  = maxVideoSeconds * videoFPS
	maxVideoSide    = 480
	maxVideoBytes   = 6 << 20
	maxVideos       = 6 // esperando para aparecer
	videoEvery      = 20 * time.Second
)

var (
	ErrVideoOff  = errors.New("Os vídeos estão desligados no computador.")
	ErrBadVideo  = errors.New("Não consegui ler esse vídeo. Tente outro.")
	ErrVideoFull = errors.New("Já há muitos vídeos esperando. Tente daqui a pouco.")
	ErrVideoSoon = errors.New("Espere um pouco para mandar outro vídeo.")
)

// Video é um vídeo curto e sem som para a tela.
type Video struct {
	From   string
	Frames []image.Image
	FPS    int
}

// AllowVideos liga ou desliga os vídeos; desligar descarta os que esperavam.
func (p *Party) AllowVideos(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.videosOn = on; !on {
		p.videos = nil
	}
}

// NextVideo retorna o próximo vídeo a mostrar, se há algum.
func (p *Party) NextVideo() (Video, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.videos) == 0 {
		return Video{}, false
	}
	v := p.videos[0]
	p.videos = p.videos[1:]
	return v, true
}

// checkVideoLocked diz se owner pode mandar um vídeo agora.
func (p *Party) checkVideoLocked(owner guest) error {
	switch {
	case !p.videosOn:
		return ErrVideoOff
	case p.now().Sub(p.lastVideo[owner]) < videoEvery:
		return ErrVideoSoon
	case len(p.videos) >= maxVideos:
		return ErrVideoFull
	}
	return nil
}

func (p *Party) serveVideo(w http.ResponseWriter, r *http.Request) {
	owner := guestOf(r)
	p.mu.Lock()
	err := p.checkVideoLocked(owner)
	p.mu.Unlock()
	if err != nil {
		finish(w, err)
		return
	}
	// Um de cada vez: abrir as fotos ocupa memória e processador, e a música está tocando.
	p.decoding.Lock()
	defer p.decoding.Unlock()
	frames, err := readFrames(http.MaxBytesReader(w, r.Body, maxVideoBytes))
	if err != nil {
		finish(w, err)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.checkVideoLocked(owner); err != nil {
		finish(w, err)
		return
	}
	for g, t := range p.lastVideo {
		if p.now().Sub(t) >= videoEvery {
			delete(p.lastVideo, g)
		}
	}
	p.lastVideo[owner] = p.now()
	p.videos = append(p.videos, Video{From: cleanName(r.URL.Query().Get("name")), Frames: frames, FPS: videoFPS})
	finish(w, nil)
}

func readFrames(r io.Reader) ([]image.Image, error) {
	var frames []image.Image
	for {
		var size uint32
		if err := binary.Read(r, binary.BigEndian, &size); err == io.EOF && len(frames) > 0 {
			return frames, nil
		} else if err != nil || size > maxVideoBytes || len(frames) == maxVideoFrames {
			return nil, ErrBadVideo
		}
		data, err := io.ReadAll(io.LimitReader(r, int64(size)))
		if err != nil || len(data) != int(size) {
			return nil, ErrBadVideo
		}
		// As medidas são conferidas antes de abrir a foto: uma pequena no arquivo pode ser enorme na memória.
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxVideoSide || cfg.Height > maxVideoSide {
			return nil, ErrBadVideo
		}
		if len(frames) > 0 && frames[0].Bounds().Size() != image.Pt(cfg.Width, cfg.Height) {
			return nil, ErrBadVideo
		}
		img, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, ErrBadVideo
		}
		frames = append(frames, img)
	}
}
