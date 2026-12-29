package gui

import (
	"slices"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"pioke/pkg/playback"
	"pioke/pkg/scoring"
	"pioke/pkg/song"
	"pioke/pkg/synth"
)

func testItems() []song.SongMetadata {
	return []song.SongMetadata{
		{FilePath: "songs/a.yaml", Title: "A", Artist: "Artist A", BPM: 90, Key: "C"},
		{FilePath: "songs/b.yaml", Title: "B", Artist: "Artist B", BPM: 100, Key: "D"},
		{FilePath: "songs/c.yaml", Title: "C", Artist: "Artist C", BPM: 110, Key: "E"},
	}
}

func newTestSelectScreen(items []song.SongMetadata) *SelectScreen {
	return NewSelectScreen(items, Settings{Timbre: synth.TimbreAdditive, Guide: 100, Preset: scoring.PresetMedium})
}

func TestSelectScreenMoveSelectionWrapsAround(t *testing.T) {
	s := newTestSelectScreen(testItems()) // 3 items: indexes 0,1,2

	s.MoveSelection(-1)
	if s.selected != 2 {
		t.Errorf("want to wrap around to the last item (2) going up from the top, got %d", s.selected)
	}

	s.MoveSelection(1)
	if s.selected != 0 {
		t.Fatalf("want to go back to the first item (0), got %d", s.selected)
	}

	s.MoveSelection(-1)
	s.MoveSelection(-1)
	if s.selected != 1 {
		t.Errorf("want selected=1 after wrapping backwards twice from 0, got %d", s.selected)
	}

	s.MoveSelection(2)
	if s.selected != 0 {
		t.Errorf("want to wrap around to the first item (0) going past the end, got %d", s.selected)
	}
}

func TestSelectScreenMoveSelectionEmptyList(t *testing.T) {
	s := newTestSelectScreen(nil)
	s.MoveSelection(1)
	if s.selected != 0 {
		t.Errorf("want selected=0 with an empty list, got %d", s.selected)
	}
}

func TestSelectScreenConfirm(t *testing.T) {
	s := newTestSelectScreen(testItems())
	s.MoveSelection(1)

	chosen := s.Confirm()
	if chosen == nil || chosen.Title != "B" {
		t.Fatalf("want song 'B', got %v", chosen)
	}
}

func TestSelectScreenConfirmEmptyList(t *testing.T) {
	s := newTestSelectScreen(nil)
	if chosen := s.Confirm(); chosen != nil {
		t.Errorf("want nil with an empty list, got %v", chosen)
	}
}

func TestSelectScreenHitTest(t *testing.T) {
	s := newTestSelectScreen(testItems())

	if row := s.HitTest(50, 0); row != -1 {
		t.Errorf("want -1 above the list, got %d", row)
	}

	if row := s.HitTest(50, selectListStartY); row != 0 {
		t.Errorf("want row 0, got %d", row)
	}

	if row := s.HitTest(50, selectListStartY+rowHeight+1); row != 1 {
		t.Errorf("want row 1, got %d", row)
	}

	if row := s.HitTest(50, selectListStartY+rowHeight*len(testItems())); row != -1 {
		t.Errorf("want -1 below the last row, got %d", row)
	}
}

// press simulates a sequence of keys and returns the last action asked for.
func press(s *SelectScreen, keys ...navKey) action {
	last := actionNone
	for _, k := range keys {
		if act := s.Navigate(k); act != actionNone {
			last = act
		}
	}
	return last
}

func TestExportButton(t *testing.T) {
	s := newTestSelectScreen(testItems())
	if got := press(s, navDown, navRight, navConfirm); got != actionExport || s.Confirm().Title != "B" {
		t.Errorf("▶ and OK should export song B: action %d, song %s", got, s.Confirm().Title)
	}
	for _, back := range []navKey{navLeft, navBack, navUp, navDown} {
		press(s, navRight)
		if got := press(s, back, navConfirm); got != actionPlay {
			t.Errorf("key %d should leave the button: action %d", back, got)
		}
	}

	y := selectListStartY + rowHeight + 5
	if got := s.PointAt(exportX+10, y, true); got != actionExport || s.selected != 1 {
		t.Errorf("click on the button: action %d, row %d", got, s.selected)
	}
	if got := s.PointAt(100, y, true); got != actionPlay {
		t.Errorf("click on the title: action %d", got)
	}
	if got := press(newTestSelectScreen(nil), navRight, navConfirm); got != actionNone {
		t.Errorf("empty list: action %d", got)
	}
}

// Everything must be reachable with just the arrows and OK of a remote.
func TestTopButtonsReachableWithRemote(t *testing.T) {
	s := newTestSelectScreen(testItems())
	if press(s, navUp, navConfirm) != actionMenu {
		t.Error("going up from the first song and OK should open the settings")
	}
	press(s, navRight, navConfirm)
	if s.focused != topView || !s.Settings().ByArtist {
		t.Errorf("focus on %d, by artist %v", s.focused, s.Settings().ByArtist)
	}
	press(s, navDown)
	if s.focused != topNone || s.selected != 0 {
		t.Errorf("going down should return to the first song: focus %d, song %d", s.focused, s.selected)
	}
	if press(s, navDown, navConfirm) != actionPlay || s.Confirm().Title != "B" {
		t.Error("back in the list, OK should play the selected song")
	}
}

func TestTopButtonsWithMouse(t *testing.T) {
	s := newTestSelectScreen(testItems())
	x, y, w, h := topBox(topMenu)
	if s.PointAt(x+5, y+5, true) != actionMenu {
		t.Error("the button should open the settings")
	}
	s.PointAt(100, selectListStartY+5, false)
	if s.focused != topNone {
		t.Error("moving the mouse to the list should take the focus off the buttons")
	}
	if topAt(x-1, y) != topNone || topAt(x+w, y+h) != topNone {
		t.Error("there is nothing outside the buttons")
	}
}

func TestSettingsApplyToPlayback(t *testing.T) {
	got := Settings{Timbre: synth.TimbreKarplus, Record: true, Transpose: -2, Speed: 90}.apply(playback.Options{SongFile: "x"})
	want := playback.Options{Timbre: synth.TimbreKarplus, Record: true, NoGuide: true, Transpose: -2, Speed: 90, SongFile: "x"}
	if got != want {
		t.Errorf("options = %+v, want %+v", got, want)
	}
}

func TestSelectScreenScrollKeepsSelectionVisible(t *testing.T) {
	items := make([]song.SongMetadata, visibleRows+5)
	for i := range items {
		items[i] = song.SongMetadata{FilePath: "songs/x.yaml", Title: "Song"}
	}
	s := newTestSelectScreen(items)

	for range visibleRows + 3 {
		s.MoveSelection(1)
	}

	if s.selected < s.scrollOffset || s.selected >= s.scrollOffset+visibleRows {
		t.Fatalf("the selection (%d) left the visible window [%d, %d)", s.selected, s.scrollOffset, s.scrollOffset+visibleRows)
	}

	// goes back exactly to index 0 (without wrapping around to the other end, which is tested
	// separately in TestSelectScreenMoveSelectionWrapsAround).
	for range visibleRows + 3 {
		s.MoveSelection(-1)
	}
	if s.selected != 0 {
		t.Fatalf("want selected=0, got %d", s.selected)
	}
	if s.scrollOffset != 0 {
		t.Errorf("want scrollOffset=0 back at the top, got %d", s.scrollOffset)
	}
}

// Regression: an artist/title with odd white space (a line break embedded by some score exporter)
// must not become multi-line text that runs over the neighboring row of the list.
func TestBuildSongLabelCollapsesWhitespace(t *testing.T) {
	item := song.SongMetadata{Title: "Antigo Lugar", Artist: "Música de\nCARLOS NIEHUES\nMARCOS VENICIUS"}
	label := buildSongLabel(item)
	if strings.ContainsAny(label, "\n\r\t") {
		t.Fatalf("the label should not have line breaks/tabs: %q", label)
	}
	if label != "Antigo Lugar · Música de CARLOS NIEHUES MARCOS VENICIUS" {
		t.Errorf("want spaces collapsed into a single line, got %q", label)
	}
}

func TestTruncateToWidthKeepsShortStringsUnchanged(t *testing.T) {
	fonts := NewFonts()
	if got := truncateToWidth("short", fonts.Preview, 10000); got != "short" {
		t.Errorf("a short string should not be cut, got %q", got)
	}
}

func TestTruncateToWidthShrinksLongStrings(t *testing.T) {
	fonts := NewFonts()
	long := strings.Repeat("a really long text ", 20)
	got := truncateToWidth(long, fonts.Preview, 200)
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("want an ellipsis at the end of the cut text, got %q", got)
	}
	if text.Advance(got, fonts.Preview) > 200 {
		t.Errorf("the cut text still exceeds maxWidth: %q", got)
	}
}

func TestIdleMouseDoesNotOverrideKeyboard(t *testing.T) {
	items := []song.SongMetadata{{Title: "A"}, {Title: "B"}, {Title: "C"}}
	s := newTestSelectScreen(items)
	const x, y = 100, selectListStartY + 5 // over the first row

	s.PointAt(x, y, false)
	s.MoveSelection(2)
	s.PointAt(x, y, false)
	if s.selected != 2 {
		t.Errorf("a still mouse changed the selection to %d", s.selected)
	}

	s.PointAt(x, y+rowHeight, false)
	if s.selected != 1 {
		t.Errorf("moving the mouse should select row 1, got %d", s.selected)
	}

	s.MoveSelection(1)
	if s.PointAt(x, y+rowHeight, true) != actionPlay || s.selected != 1 {
		t.Errorf("a click with the mouse still should confirm row 1, got %d", s.selected)
	}
	if s.PointAt(x, 5, true) != actionNone {
		t.Error("a click outside the list should not confirm")
	}
}

func TestToneAndSpeedWrapAround(t *testing.T) {
	tone, speed := options[rowOf(optionTone)], options[rowOf(optionSpeed)]
	s := Settings{Speed: 100}
	for step, want := range map[int][]int{1: {6, -6, -5}, -1: {-6, 6, 5}} {
		s.Transpose = 0
		var got []int
		for i := range 8 {
			tone.change(&s, step)
			if i >= 5 {
				got = append(got, s.Transpose)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("step %d: keys %v, want %v", step, got, want)
		}
	}
	for _, tc := range []struct{ from, step, want int }{{100, 1, 110}, {100, -1, 90}, {150, 1, 50}, {50, -1, 150}, {85, 1, 90}, {85, -1, 80}} {
		s.Speed = tc.from
		if speed.change(&s, tc.step); s.Speed != tc.want {
			t.Errorf("speed %d step %d = %d, want %d", tc.from, tc.step, s.Speed, tc.want)
		}
	}
}

func TestSearch(t *testing.T) {
	s := newTestSelectScreen([]song.SongMetadata{
		{Title: "Manhã de Amor", Artist: "Chiquinha Gonzaga"}, {Title: "Roda, Ioiô", Artist: "Chiquinha Gonzaga"}, {Title: "Jingle Bells", Artist: "James Pierpont"},
	})
	s.MoveSelection(2)
	for query, want := range map[string]int{"": 3, "MANHA": 1, "chiquinha": 2, "gonzaga ioio": 1, "bells amor": 0, "  ": 3} {
		s.SetQuery(query)
		if len(s.items) != want || len(s.labels) != want || s.selected != 0 {
			t.Errorf("search %q found %d songs (row %d), want %d", query, len(s.items), s.selected, want)
		}
	}

	s.SetQuery("jingle")
	if press(s, navConfirm) != actionPlay || s.Confirm().Title != "Jingle Bells" {
		t.Errorf("Enter should play the song found, not %v", s.Confirm())
	}
	s.SetQuery("none of this")
	if press(s, navConfirm) != actionNone || press(s, navRight, navConfirm) != actionNone {
		t.Error("without a result there is nothing to play")
	}
	press(s, navBack)
	if s.query != "" || len(s.items) != 3 {
		t.Error("Esc should clear the search")
	}
}

func TestChangeOptionDuringSong(t *testing.T) {
	s := newTestSelectScreen(testItems())
	if got := s.changeOption(optionTone, -1); got != "Key -1" || s.Settings().Transpose != -1 {
		t.Errorf("key: %q, %+v", got, s.Settings())
	}
	s.changeOption(optionTone, 1)
	if got := s.changeOption(optionTone, 1); got != "Key +1" {
		t.Errorf("key: %q", got)
	}
	if got := s.changeOption(optionSpeed, -1); got != "Speed 90%" || s.Settings().Speed != 90 {
		t.Errorf("speed: %q, %+v", got, s.Settings())
	}
}

func TestLyricsOnlyFilter(t *testing.T) {
	s := newTestSelectScreen([]song.SongMetadata{
		{Title: "Estudo", FilePath: "1"}, {Title: "Roda", FilePath: "2", HasLyrics: true}, {Title: "Tema", FilePath: "3"}, {Title: "Tema cantado", FilePath: "4", HasLyrics: true},
	})
	s.MoveSelection(3)
	s.setOption(rowOf("Songs"), 1)
	if len(s.items) != 2 || s.Confirm().Title != "Tema cantado" {
		t.Errorf("with lyrics: %d songs, selected %v", len(s.items), s.Confirm())
	}
	s.SetQuery("tema")
	if len(s.items) != 1 {
		t.Errorf("search with the filter found %d songs, want 1", len(s.items))
	}
	s.SetQuery("estudo")
	if press(s, navConfirm) != actionNone {
		t.Error("the song without lyrics should be hidden")
	}
	// Even with an empty list it is possible to get to the option and turn the filter off.
	if press(s, navUp, navConfirm) != actionMenu {
		t.Error("did not open the settings")
	}
	s.setOption(rowOf("Songs"), 1)
	if s.Settings().LyricsOnly || len(s.items) != 1 {
		t.Errorf("filter off: %+v, %d songs", s.Settings(), len(s.items))
	}
}

func TestViewByArtist(t *testing.T) {
	s := newTestSelectScreen([]song.SongMetadata{
		{Title: "Ave Maria", Artist: "Schubert", FilePath: "1"}, {Title: "Baião", FilePath: "2"}, {Title: "Manhã", Artist: "Chiquinha  Gonzaga", FilePath: "3"}, {Title: "Roda", Artist: "chiquinha gonzaga", FilePath: "4"},
	})
	s.MoveSelection(3)
	s.toggleView()
	var got []string
	for i, item := range s.items {
		if s.startsArtist(i) {
			got = append(got, "["+s.artists[i]+"]")
		}
		got = append(got, item.Title)
	}
	want := []string{"[Chiquinha Gonzaga]", "Manhã", "Roda", "[Schubert]", "Ave Maria", "[No artist]", "Baião"}
	if !slices.Equal(got, want) {
		t.Errorf("by artist: %q", got)
	}
	if s.Confirm().Title != "Roda" || s.labels[1] != "Roda" {
		t.Errorf("the selection should follow the song: %v, %q", s.Confirm(), s.labels)
	}

	s.MoveSelection(-1)
	s.toggleView()
	s.toggleView()
	if s.selected != 0 {
		t.Errorf("whoever is at the top should stay at the top, not at %d", s.selected)
	}

	s.SetQuery("gonzaga")
	if len(s.items) != 2 || len(s.artists) != 2 {
		t.Errorf("search by artist found %d songs", len(s.items))
	}
	s.SetQuery("")
	x, y, _, _ := topBox(topView)
	s.PointAt(x+5, y+5, true) // the button next to the search
	if s.Settings().ByArtist || s.items[0].Title != "Ave Maria" || s.artists != nil {
		t.Errorf("back to song order: %+v", s.items)
	}
}
