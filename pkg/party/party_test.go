package party

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"pioke/pkg/song"
)

func testParty() *Party {
	return New([]song.SongMetadata{
		{FilePath: "secret/1.kar", Title: "Evidências", Artist: "Chitãozinho &\nXororó"},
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
		t.Fatalf("queue: %+v", q)
	}
	if err := p.cancel(bia, q[0].ID); err != ErrNotYours {
		t.Errorf("took out someone else's request: %v", err)
	}
	if err := p.cancel(ana, q[0].ID); err != nil {
		t.Error(err)
	}
	r, ok := p.Next()
	if !ok || r.Song.Title != "Papel Machê" {
		t.Errorf("next: %+v", r)
	}
	p.SetPlaying(r)
	if s := p.state(ana); s.Playing == nil || !s.Playing.Mine || len(s.Queue) != 1 || s.Queue[0].Mine {
		t.Errorf("for Ana: %+v", s)
	}
	if s := p.state(bia); s.Playing.Mine || !s.Queue[0].Mine {
		t.Errorf("for Bia: %+v", s)
	}
	p.Remove(p.Queue()[0].ID)
	if _, ok := p.Next(); ok {
		t.Error("the queue should be empty")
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
		if p.react(guest{1}, "fire", "Ana") == nil {
			sent++
		}
	}
	if sent != reactionBurst {
		t.Errorf("the burst let %d through", sent)
	}
	now = now.Add(reactionEvery)
	if err := p.react(guest{1}, "fire", "Ana"); err != nil {
		t.Error(err)
	}
	if err := p.react(guest{1}, "fire", "Ana"); !errors.Is(err, ErrTooFast) {
		t.Error(err)
	}
	if err := p.react(guest{2}, "<b>", "Bia"); err == nil {
		t.Error("an unknown emoji went through")
	}
	if got := p.TakeReactions(); len(got) != reactionBurst+1 || got[0] != (Reaction{"fire", "Ana"}) || p.TakeReactions() != nil {
		t.Errorf("reactions: %+v", got)
	}
}

func TestSearch(t *testing.T) {
	p := testParty()
	if page, total := p.search("mache JOAO", anyArtist, 0, 10); total != 1 || page[0].id != 1 {
		t.Errorf("%+v", page)
	}
	if page, total := p.search("", anyArtist, 1, 2); total != 4 || len(page) != 2 || page[0].id != 1 {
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
		"page":                     {nil, "GET", "/", "", 200},
		"from outside the network": {func(r *http.Request) { r.RemoteAddr = "8.8.8.8:1" }, "GET", "/", "", 403},
		"by another name":          {func(r *http.Request) { r.Host = "site.example" }, "GET", "/api/state", "", 403},
		"local IPv6":               {func(r *http.Request) { r.RemoteAddr = "[fe80::1%eth0]:1" }, "GET", "/", "", 200},
		"someone else's request":   {func(r *http.Request) { r.Header.Del(guestHeader) }, "POST", "/api/queue", ask, 403},
		"empty request":            {nil, "POST", "/api/queue", `{"name":"Ana"}`, 409},
		"large request":            {nil, "POST", "/api/queue", `{"name":"` + strings.Repeat("a", 2000) + `"}`, 400},
		"nonsense request":         {nil, "POST", "/api/queue", `oi`, 400},
		"emoji":                    {nil, "POST", "/api/react", `{"emoji":"clap"}`, 204},
		"remove what is not there": {nil, "DELETE", "/api/queue/99", "", 409},
		"nonsense video":           {nil, "POST", "/api/video", "hi, how are you?", 409},
		"command without singing":  {nil, "POST", "/api/control", `{"command":"pause"}`, 409},
		"program file":             {nil, "GET", "/server.go", "", 404},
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
		t.Errorf("state: %s", body)
	}
	_, songs := do(nil, "GET", "/api/songs?q=evid", "")
	if !strings.Contains(songs, "Evidências") || strings.Contains(songs, "secret") {
		t.Errorf("songs: %s", songs)
	}
}

func TestServe(t *testing.T) {
	s, err := Serve(testParty())
	if err != nil {
		t.Fatal(err)
	}
	other, err := Serve(testParty()) // the port is already taken
	if err != nil || other.port == s.port {
		t.Fatalf("second page on port %d (err %v)", other.port, err)
	}
	other.Close()
	s.Close()
}

func TestOnlyTheSingerControls(t *testing.T) {
	p := testParty()
	ana, bia := guest{1}, guest{2}
	p.add(ana, 0, "Ana")
	p.add(bia, 1, "Bia")
	if p.control(bia, Start) != ErrNotNext || p.control(ana, Pause) != ErrNotSinging {
		t.Error("nobody is singing yet, and Bia is not next")
	}
	if p.control(ana, Start) != nil || len(p.TakeCommands()) != 1 {
		t.Error("the next in the queue should be able to start")
	}
	r, _ := p.Next()
	p.control(ana, Start)
	p.SetPlaying(r)
	if p.TakeCommands() != nil {
		t.Error("a command from before the song was left over")
	}
	if p.control(bia, ToneUp) != ErrNotSinging || p.control(ana, "x") != ErrBadCommand || p.control(bia, Start) != ErrNotNext {
		t.Error("only the singer commands, and only with what exists")
	}
	for i := range maxCommands + 1 {
		if err := p.control(ana, ToneUp); (err != nil) != (i == maxCommands) {
			t.Errorf("command %d: %v", i, err)
		}
	}
	p.SetStatus(Status{Paused: true, Tone: 2, Speed: 90})
	if s := p.state(ana).Playing; !s.Paused || s.Tone != 2 || s.Speed != 90 {
		t.Errorf("state: %+v", s)
	}
	p.SetPlaying(Request{Song: r.Song}) // picked on screen
	if p.control(guest{}, Pause) != ErrNotSinging {
		t.Error("a song picked on screen does not belong to any phone")
	}
}

func clip(t *testing.T, sizes ...image.Point) string {
	var b bytes.Buffer
	for _, s := range sizes {
		var photo bytes.Buffer
		if err := jpeg.Encode(&photo, image.NewGray(image.Rectangle{Max: s}), nil); err != nil {
			t.Fatal(err)
		}
		binary.Write(&b, binary.BigEndian, uint32(photo.Len()))
		b.Write(photo.Bytes())
	}
	return b.String()
}

func TestVideos(t *testing.T) {
	p := testParty()
	now := time.Unix(1000, 0)
	p.now = func() time.Time { return now }
	h := p.handler()
	send := func(who, body string) int {
		r := httptest.NewRequest("POST", "/api/video?name=Ana", strings.NewReader(body))
		r.RemoteAddr, r.Host = "192.168.0.7:5000", "192.168.0.2:8080"
		r.Header.Set(guestHeader, strings.Repeat(who, 32))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	small := image.Pt(32, 48)
	good := clip(t, small, small, small)
	many := make([]image.Point, maxVideoFrames+1)
	for i := range many {
		many[i] = small
	}
	for name, body := range map[string]string{
		"empty": "", "cut short": good[:len(good)-5], "long": clip(t, many...),
		"large": clip(t, image.Pt(maxVideoSide+1, 10)), "changes size": clip(t, small, image.Pt(48, 32)),
	} {
		if code := send("a", body); code != 409 {
			t.Errorf("%s video: %d", name, code)
		}
	}
	if send("a", good) != 204 || send("a", good) != 429 || send("b", good) != 204 {
		t.Error("each person sends one video at a time")
	}
	now = now.Add(videoEvery)
	if code := send("a", good); code != 204 {
		t.Errorf("after the wait: %d", code)
	}
	if v, ok := p.NextVideo(); !ok || v.From != "Ana" || len(v.Frames) != 3 || v.Frames[0].Bounds().Size() != small {
		t.Errorf("video: %+v", v)
	}
	p.AllowVideos(false)
	if _, ok := p.NextVideo(); ok || send("c", good) != 409 || p.state(guest{}).Videos {
		t.Error("when off, there are no videos")
	}
}

func TestVotes(t *testing.T) {
	p := testParty()
	now := time.Unix(1000, 0)
	p.now = func() time.Time { return now }
	ana, bia, caio := guest{1}, guest{2}, guest{3}
	if p.vote(bia, 5) != ErrNoVoting {
		t.Error("without a song there is no vote")
	}
	p.add(ana, 0, "Ana")
	r, _ := p.Next()
	p.SetPlaying(r)
	for _, g := range []guest{ana, bia, caio} {
		p.state(g)
	}
	if p.vote(ana, 10) != ErrOwnVote || p.vote(bia, 0) != ErrBadVote || p.vote(bia, 11) != ErrBadVote {
		t.Error("an invalid vote went through")
	}
	p.vote(bia, 2)
	p.vote(bia, 7) // changed their mind
	p.vote(caio, 10)
	p.SetIdle() // on the result the voting goes on
	if a := p.Audience(); a != (Audience{Votes: 2, Score: 85, Present: 2}) {
		t.Errorf("audience: %+v", a)
	}
	if v := p.state(bia).Voting; v.Vote != 7 || v.Mine || !p.state(ana).Voting.Mine {
		t.Errorf("ballot: %+v", v)
	}
	now = now.Add(time.Minute)
	if a := p.Audience(); a.Present != 0 || a.Votes != 2 {
		t.Errorf("someone who left still counts in the votes, but not as present: %+v", a)
	}
	p.CloseVoting()
	if p.state(bia).Voting != nil || p.Audience() != (Audience{}) {
		t.Error("the voting should have closed")
	}
}

func TestArtists(t *testing.T) {
	p := New([]song.SongMetadata{
		{Title: "No artist"}, {Title: "Yesterday", Artist: "The  Beatles"}, {Title: "Águas de Março", Artist: "Elis Regina"},
		{Title: "Help!", Artist: "the beatles"}, {Title: "Madalena", Artist: "Élis Regina"},
	})
	page, total := p.searchArtists("", 0, 10)
	want := []foundArtist{{0, "Elis Regina", 2}, {1, "The Beatles", 2}, {2, "", 1}}
	if total != 3 || !slices.Equal(page, want) {
		t.Errorf("artists: %+v", page)
	}
	if page, total := p.searchArtists("", 1, 1); total != 3 || len(page) != 1 || page[0].ID != 1 {
		t.Errorf("second page: %+v", page)
	}
	if page, _ := p.searchArtists("help", 0, 10); len(page) != 1 || page[0] != (foundArtist{1, "The Beatles", 1}) {
		t.Errorf("search by title: %+v", page)
	}
	if songs, total := p.search("", 1, 0, 10); total != 2 || songs[0].song.Title != "Yesterday" || songs[1].song.Title != "Help!" {
		t.Errorf("the artist's songs: %+v", songs)
	}
	if songs, total := p.search("", 99, 5, 10); total != 0 || songs != nil {
		t.Errorf("artist that does not exist: %+v", songs)
	}
}
