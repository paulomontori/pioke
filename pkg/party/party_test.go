package party

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pioke/pkg/song"
)

func testParty() *Party {
	return New([]song.SongMetadata{
		{FilePath: "segredo/1.kar", Title: "Evidências", Artist: "Chitãozinho &\nXororó"},
		{FilePath: "2", Title: "Papel Machê", Artist: "João Bosco"},
		{FilePath: "3", Title: "Help!", Artist: "The Beatles"},
		{FilePath: "4", Title: "Yesterday", Artist: "The Beatles"},
	})
}

func TestQueue(t *testing.T) {
	p := testParty()
	ana, bia := guest{1}, guest{2}
	for _, tc := range []struct {
		who  guest
		song int
		name string
		want error
	}{
		{ana, 0, "  Ana\n\x00 ", nil},
		{bia, 0, "Bia", ErrRepeated},
		{ana, 1, " \n", ErrNoName},
		{ana, 9, "Ana", ErrUnknownSong},
		{ana, -1, "Ana", ErrUnknownSong},
		{ana, 1, "Ana", nil},
		{bia, 2, strings.Repeat("é", 50), nil},
	} {
		if err := p.add(tc.who, tc.song, tc.name); err != tc.want {
			t.Errorf("%+v: %v", tc, err)
		}
	}
	q := p.Queue()
	if len(q) != 3 || q[0].Singer != "Ana" || q[0].Song.Artist != "Chitãozinho & Xororó" || q[2].Singer != strings.Repeat("é", maxName) {
		t.Fatalf("fila: %+v", q)
	}
	if err := p.cancel(bia, q[0].ID); err != ErrNotYours {
		t.Errorf("tirou o pedido dos outros: %v", err)
	}
	if err := p.cancel(ana, q[0].ID); err != nil {
		t.Error(err)
	}
	r, ok := p.Next()
	if !ok || r.Song.Title != "Papel Machê" {
		t.Errorf("próxima: %+v", r)
	}
	p.SetPlaying(r)
	if s := p.state(ana); s.Playing == nil || !s.Playing.Mine || len(s.Queue) != 1 || s.Queue[0].Mine {
		t.Errorf("para a Ana: %+v", s)
	}
	if s := p.state(bia); s.Playing.Mine || !s.Queue[0].Mine {
		t.Errorf("para a Bia: %+v", s)
	}
	p.Remove(p.Queue()[0].ID)
	if _, ok := p.Next(); ok {
		t.Error("a fila deveria estar vazia")
	}
}

func TestQueueLimit(t *testing.T) {
	p := testParty()
	for i := range maxPerPerson {
		if err := p.add(guest{1}, i, "Ana"); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.add(guest{1}, 3, "Ana"); err != ErrTooMany {
		t.Error(err)
	}
	if err := p.add(guest{2}, 3, "Bia"); err != nil {
		t.Error(err)
	}
}

func TestReactions(t *testing.T) {
	p := testParty()
	now := time.Unix(1000, 0)
	p.now = func() time.Time { return now }
	sent := 0
	for range 20 {
		if p.react(guest{1}, "fogo", "Ana") == nil {
			sent++
		}
	}
	if sent != reactionBurst {
		t.Errorf("a rajada deixou passar %d", sent)
	}
	now = now.Add(reactionEvery)
	if err := p.react(guest{1}, "fogo", "Ana"); err != nil {
		t.Error(err)
	}
	if err := p.react(guest{1}, "fogo", "Ana"); !errors.Is(err, ErrTooFast) {
		t.Error(err)
	}
	if err := p.react(guest{2}, "<b>", "Bia"); err == nil {
		t.Error("emoji desconhecido passou")
	}
	if got := p.TakeReactions(); len(got) != reactionBurst+1 || got[0] != (Reaction{"fogo", "Ana"}) || p.TakeReactions() != nil {
		t.Errorf("reações: %+v", got)
	}
}

func TestSearch(t *testing.T) {
	p := testParty()
	if page, total := p.search("mache JOAO", 0, 10); total != 1 || page[0].id != 1 {
		t.Errorf("%+v", page)
	}
	if page, total := p.search("", 1, 2); total != 4 || len(page) != 2 || page[0].id != 1 {
		t.Errorf("%d: %+v", total, page)
	}
}

func TestHTTP(t *testing.T) {
	h := testParty().handler()
	do := func(change func(*http.Request), method, path, body string) (int, string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr, r.Host = "192.168.0.7:5000", "192.168.0.2:8080"
		r.Header.Set(guestHeader, strings.Repeat("a", 32))
		if change != nil {
			change(r)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		b, _ := io.ReadAll(w.Body)
		return w.Code, string(b)
	}
	const ask = `{"song":0,"name":"Ana"}`
	for name, tc := range map[string]struct {
		change             func(*http.Request)
		method, path, body string
		want               int
	}{
		"página":              {nil, "GET", "/", "", 200},
		"de fora da rede":     {func(r *http.Request) { r.RemoteAddr = "8.8.8.8:1" }, "GET", "/", "", 403},
		"por outro nome":      {func(r *http.Request) { r.Host = "site.exemplo" }, "GET", "/api/state", "", 403},
		"IPv6 local":          {func(r *http.Request) { r.RemoteAddr = "[fe80::1%eth0]:1" }, "GET", "/", "", 200},
		"pedido de outro":     {func(r *http.Request) { r.Header.Del(guestHeader) }, "POST", "/api/queue", ask, 403},
		"pedido vazio":        {nil, "POST", "/api/queue", `{"name":"Ana"}`, 409},
		"pedido grande":       {nil, "POST", "/api/queue", `{"name":"` + strings.Repeat("a", 2000) + `"}`, 400},
		"pedido sem sentido":  {nil, "POST", "/api/queue", `oi`, 400},
		"emoji":               {nil, "POST", "/api/react", `{"emoji":"palmas"}`, 204},
		"tirar o que não tem": {nil, "DELETE", "/api/queue/99", "", 409},
		"arquivo do programa": {nil, "GET", "/server.go", "", 404},
	} {
		if got, body := do(tc.change, tc.method, tc.path, tc.body); got != tc.want {
			t.Errorf("%s: %d %s", name, got, body)
		}
	}
	if code, body := do(nil, "POST", "/api/queue", ask); code != 204 {
		t.Fatalf("%d %s", code, body)
	}
	_, body := do(nil, "GET", "/api/state", "")
	var s state
	if json.Unmarshal([]byte(body), &s) != nil || len(s.Queue) != 1 || s.Queue[0].Singer != "Ana" || !s.Queue[0].Mine {
		t.Errorf("estado: %s", body)
	}
	_, songs := do(nil, "GET", "/api/songs?q=evid", "")
	if !strings.Contains(songs, "Evidências") || strings.Contains(songs, "segredo") {
		t.Errorf("músicas: %s", songs)
	}
}

func TestServe(t *testing.T) {
	s, err := Serve(testParty())
	if err != nil {
		t.Fatal(err)
	}
	other, err := Serve(testParty()) // a porta já está ocupada
	if err != nil || other.port == s.port {
		t.Fatalf("segunda página na porta %d (err %v)", other.port, err)
	}
	other.Close()
	s.Close()
}
