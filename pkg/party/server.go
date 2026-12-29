package party

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"pioke/pkg/i18n"
)

//go:embed web
var webFiles embed.FS

const (
	firstPort = 8080
	portTries = 10
	pageSize  = 50

	guestHeader = "X-Pioke-Guest" // the code each phone draws for itself
)

// Server serves the phones on the local network.
type Server struct {
	http *http.Server
	port int
}

// Serve opens p's page on all of the computer's networks, on the first free port from 8080 on.
func Serve(p *Party) (*Server, error) {
	var l net.Listener
	var err error
	for port := firstPort; port < firstPort+portTries; port++ {
		if l, err = net.Listen("tcp", ":"+strconv.Itoa(port)); err == nil {
			break
		}
	}
	if err != nil {
		return nil, i18n.Errorf("error opening the phones' page: %w", err)
	}
	s := &Server{
		port: l.Addr().(*net.TCPAddr).Port,
		http: &http.Server{
			Handler:           p.handler(),
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      40 * time.Second,
			IdleTimeout:       time.Minute,
			MaxHeaderBytes:    8 << 10,
		},
	}
	go s.http.Serve(l)
	return s, nil
}

func (s *Server) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if s.http.Shutdown(ctx) != nil {
		s.http.Close()
	}
}

// URL returns the address to open on the phone, or "" if the computer is not on any network.
func (s *Server) URL() string {
	ip := localIP()
	if !ip.IsValid() {
		return ""
	}
	return fmt.Sprintf("http://%s:%d", ip, s.port)
}

// localIP returns the computer's address on the network it reaches the internet through, which on a
// computer with virtual networks is the one the phones also use. Without internet, that of any
// local network.
func localIP() netip.Addr {
	// UDP: nothing is sent, the system only picks the route.
	if c, err := net.Dial("udp4", "192.0.2.1:9"); err == nil {
		ip := c.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()
		c.Close()
		if ip.IsPrivate() {
			return ip
		}
	}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok {
			if ip, ok := netip.AddrFromSlice(n.IP); ok && ip.Unmap().Is4() && ip.Unmap().IsPrivate() {
				return ip.Unmap()
			}
		}
	}
	return netip.Addr{}
}

func (p *Party) handler() http.Handler {
	web, err := fs.Sub(webFiles, "web")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(web))
	mux.HandleFunc("GET /api/emojis", func(w http.ResponseWriter, r *http.Request) { reply(w, Emojis) })
	mux.HandleFunc("GET /api/songs", p.serveSongs)
	mux.HandleFunc("GET /api/artists", p.serveArtists)
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) { reply(w, p.state(guestOf(r))) })
	mux.HandleFunc("POST /api/queue", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Song int    `json:"song"`
			Name string `json:"name"`
		}
		in.Song = -1
		if read(w, r, &in) {
			finish(w, p.add(guestOf(r), in.Song, in.Name))
		}
	})
	mux.HandleFunc("DELETE /api/queue/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.Atoi(r.PathValue("id"))
		finish(w, p.cancel(guestOf(r), id))
	})
	mux.HandleFunc("POST /api/react", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Emoji string `json:"emoji"`
			Name  string `json:"name"`
		}
		if read(w, r, &in) {
			finish(w, p.react(guestOf(r), in.Emoji, in.Name))
		}
	})
	mux.HandleFunc("POST /api/control", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Command Command `json:"command"`
		}
		if read(w, r, &in) {
			finish(w, p.control(guestOf(r), in.Command))
		}
	})
	mux.HandleFunc("POST /api/vote", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Value int `json:"value"`
		}
		if read(w, r, &in) {
			finish(w, p.vote(guestOf(r), in.Value))
		}
	})
	mux.HandleFunc("POST /api/video", p.serveVideo)
	return guard(mux)
}

// guard only lets in whoever is on the local network and opened the page by its IP address.
// Requiring the IP keeps an internet site, open on some device at home, from posing as the page
// (DNS rebinding); requiring the header on changes keeps it from sending requests.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		from, err := netip.ParseAddrPort(r.RemoteAddr)
		ip := from.Addr().Unmap().WithZone("")
		if err != nil || !(ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()) || !isLocalHost(r.Host) {
			http.Error(w, i18n.T("This page only works on the local network."), http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && len(r.Header.Get(guestHeader)) < 16 {
			http.Error(w, i18n.T("Open the PioKe page to take part."), http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; media-src blob:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-cache")
		next.ServeHTTP(w, r)
	})
}

func isLocalHost(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	_, err := netip.ParseAddr(host)
	return err == nil || host == "localhost"
}

func guestOf(r *http.Request) guest { return sha256.Sum256([]byte(r.Header.Get(guestHeader))) }

// searchOf returns what to search for and from which result on.
func searchOf(r *http.Request) (query string, offset int) {
	q := []rune(r.URL.Query().Get("q"))
	offset, _ = strconv.Atoi(r.URL.Query().Get("offset"))
	return string(q[:min(len(q), 60)]), min(max(offset, 0), 1<<20)
}

func (p *Party) serveArtists(w http.ResponseWriter, r *http.Request) {
	query, offset := searchOf(r)
	page, total := p.searchArtists(query, offset, pageSize)
	if page == nil {
		page = []foundArtist{}
	}
	reply(w, struct {
		Total   int           `json:"total"`
		Artists []foundArtist `json:"artists"`
	}{total, page})
}

func (p *Party) serveSongs(w http.ResponseWriter, r *http.Request) {
	artist, err := strconv.Atoi(r.URL.Query().Get("artist"))
	if err != nil {
		artist = anyArtist
	}
	query, offset := searchOf(r)
	page, total := p.search(query, artist, offset, pageSize)
	type item struct {
		ID     int    `json:"id"`
		Title  string `json:"title"`
		Artist string `json:"artist"`
	}
	out := struct {
		Total int    `json:"total"`
		Songs []item `json:"songs"`
	}{total, []item{}}
	for _, f := range page {
		out.Songs = append(out.Songs, item{f.id, f.song.Title, f.song.Artist})
	}
	reply(w, out)
}

func read(w http.ResponseWriter, r *http.Request, into any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(into); err != nil {
		http.Error(w, i18n.T("Invalid request."), http.StatusBadRequest)
		return false
	}
	return true
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

func finish(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrTooFast), errors.Is(err, ErrVideoSoon):
		http.Error(w, err.Error(), http.StatusTooManyRequests)
	case err != nil:
		http.Error(w, err.Error(), http.StatusConflict)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
