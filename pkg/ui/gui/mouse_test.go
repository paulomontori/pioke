package gui

import (
	"fmt"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"pioke/pkg/song"
)

func longList(n int) *SelectScreen {
	items := make([]song.SongMetadata, n)
	for i := range items {
		items[i] = song.SongMetadata{Title: fmt.Sprintf("Song %03d", i), FilePath: fmt.Sprint(i)}
	}
	return newTestSelectScreen(items)
}

func TestWheelScrollsWithoutWrapping(t *testing.T) {
	s := longList(40)
	const x, y = 100, selectListStartY + 2*rowHeight + 5 // third row
	s.wheel(-1, x, y)
	if s.scrollOffset != wheelRows || s.selected != wheelRows+2 {
		t.Errorf("one step down: scrolled %d, selected %d", s.scrollOffset, s.selected)
	}
	s.wheel(-1000, x, y)
	if s.scrollOffset != 40-visibleRows {
		t.Errorf("at the end: scrolled %d", s.scrollOffset)
	}
	s.wheel(1000, x, y)
	if s.scrollOffset != 0 || s.selected != 2 {
		t.Errorf("at the start: scrolled %d, selected %d", s.scrollOffset, s.selected)
	}
	for range 10 { // a touchpad sends small steps
		s.wheel(-0.1, x, y)
	}
	if s.scrollOffset < wheelRows-1 || s.scrollOffset > wheelRows {
		t.Errorf("ten tenths of a step scrolled %d", s.scrollOffset)
	}

	short := longList(3)
	short.wheel(-5, 0, 0)
	if short.scrollOffset != 0 || short.selected != 0 {
		t.Errorf("the list fits on screen, there is nothing to scroll: %d, %d", short.scrollOffset, short.selected)
	}
}

func TestHoldingAcceleratesAndStopsAtTheEnd(t *testing.T) {
	rows := func(from, to int) (n int) {
		for tick := from; tick < to; tick++ {
			n += heldSteps(tick)
		}
		return n
	}
	if n := rows(0, 24); n != 0 {
		t.Errorf("a short tap already repeated %d times", n)
	}
	first, second, third := rows(24, 84), rows(84, 144), rows(144, 204)
	if first < 5 || second <= first || third <= second {
		t.Errorf("it should speed up every second: %d, %d, %d", first, second, third)
	}

	s := longList(40)
	for tick := range 600 {
		s.glide(heldSteps(tick))
	}
	if s.selected != 39 || s.scrollOffset != 40-visibleRows {
		t.Errorf("it should stop at the last song, not at %d", s.selected)
	}
	press(s, navDown) // only a new tap wraps around
	if s.selected != 0 {
		t.Errorf("a new tap should go to the start, not to %d", s.selected)
	}
	s.glide(-5)
	if s.selected != 0 || s.focused != topNone {
		t.Error("holding up should stop at the first song")
	}
}

func TestScrollbar(t *testing.T) {
	s := longList(40)
	const x = scrollX + 5
	s.PointAt(x, listBottom()-5, true)
	if s.pressed != scrollDown || s.selected != 1 {
		t.Errorf("↓ button: part %d, song %d", s.pressed, s.selected)
	}
	s.PointAt(x, (selectListStartY+listBottom())/2, true)
	if middle := (40 - visibleRows) / 2; s.pressed != scrollTrack || s.scrollOffset < middle-1 || s.scrollOffset > middle+1 {
		t.Errorf("middle of the bar: scrolled %d", s.scrollOffset)
	}
	before := s.selected
	if s.PointAt(100, selectListStartY+5, false); s.selected != before {
		t.Error("while dragging the bar, passing over the list should not select")
	}
	s.dragTo(0)
	if s.scrollOffset != 0 {
		t.Errorf("dragged up: %d", s.scrollOffset)
	}
	s.dragTo(screenHeight)
	if s.scrollOffset != 40-visibleRows {
		t.Errorf("dragged down: %d", s.scrollOffset)
	}
	if y, h := s.thumb(); y+h > float64(listBottom()-scrollW)+0.5 {
		t.Errorf("the thumb went past the end of the bar: %.0f", y+h)
	}
	if longList(3).scrollPartAt(x, listBottom()-5) != scrollNone {
		t.Error("with nothing to scroll, there is no bar")
	}
}

func TestSearchBox(t *testing.T) {
	s := longList(40)
	s.focused = topView
	if s.PointAt(searchX+10, searchY+5, true) != actionNone || s.focused != topNone {
		t.Error("clicking the search should take the focus off the buttons")
	}
	s.typed("03", false)
	if len(s.items) != 11 { // 003 and 030 to 039
		t.Errorf("the search found %d songs", len(s.items))
	}
	s.typed("", true)
	if s.query != "0" {
		t.Errorf("after deleting: %q", s.query)
	}
	s.PointAt(searchX+searchW-5, searchY+5, true)
	if s.query != "" || len(s.items) != 40 {
		t.Errorf("the × should clear the search: %q", s.query)
	}

	s.focused = topMenu
	s.typed("a", false)
	if s.query != "a" || s.focused != topNone {
		t.Error("typing on the buttons should start the search")
	}
}

func TestPlaybackControlsAreClickable(t *testing.T) {
	fonts := NewFonts()
	for _, countdown := range []int{0, 3} {
		boxes := controlBoxes(fonts, countdown > 0, countdown)
		for i, b := range boxes {
			if got := controlAt(boxes, int(b.x+b.w/2), controlsY+5); got != b.control {
				t.Errorf("click on %q triggered %d", b.label, got)
			}
			if i > 0 && b.x < boxes[i-1].x+boxes[i-1].w-0.01 {
				t.Errorf("%q touches the previous one", b.label)
			}
		}
		if clock := sidePadding + text.Advance("00:00 / 00:00", fonts.Small); boxes[0].x < clock {
			t.Errorf("the commands go over the clock: %.0f", boxes[0].x)
		}
		if controlAt(boxes, 640, 300) != controlNone {
			t.Error("clicking the lyrics should do nothing")
		}
	}
}
