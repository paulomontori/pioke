package party

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"time"

	"pioke/pkg/i18n"
)

// The videos arrive already cut and converted by the phone into a sequence of JPEG photos, each one
// after its size in 4 bytes. This way PioKe does not need to understand each device's video
// formats.
const (
	maxVideoSeconds = 4
	videoFPS        = 12
	maxVideoFrames  = maxVideoSeconds * videoFPS
	maxVideoSide    = 480
	maxVideoBytes   = 6 << 20
	maxVideos       = 6 // waiting to appear
	videoEvery      = 20 * time.Second
)

var (
	ErrVideoOff  = i18n.Error("Videos are turned off on the computer.")
	ErrBadVideo  = i18n.Error("I couldn't read that video. Try another one.")
	ErrVideoFull = i18n.Error("There are already many videos waiting. Try again in a while.")
	ErrVideoSoon = i18n.Error("Wait a little before sending another video.")
)

// Video is a short, silent video for the screen.
type Video struct {
	From   string
	Frames []image.Image
	FPS    int
}

// AllowVideos turns the videos on or off; turning them off discards the ones waiting.
func (p *Party) AllowVideos(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.videosOn = on; !on {
		p.videos = nil
	}
}

// NextVideo returns the next video to show, if there is one.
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

// checkVideoLocked tells whether owner may send a video now.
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
	// One at a time: opening the photos takes memory and processing, and the song is playing.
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
		// The dimensions are checked before opening the photo: a small one in the file can be huge
		// in memory.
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
