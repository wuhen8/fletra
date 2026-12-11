package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A trackpad reports pixels many times a frame. The wheel must follow that
// distance instead of promoting every tiny event to a whole line, which made
// a slow drag jump and a fast one race.
func TestPreciseWheelAccumulatesFingerDistance(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts, _ := newScrollTestTerm(t)
	for i := 0; i < 30; i++ {
		ts.feed([]byte("line\r\n"))
	}
	ts.geom.cellH = 16

	d.terminalScroll(ts, ui.ScrollEvent{X: 20, Y: 50, DY: -8, Precise: true})
	if ts.scroll != 0 {
		t.Fatalf("half a cell scrolled %d lines", ts.scroll)
	}
	d.terminalScroll(ts, ui.ScrollEvent{X: 20, Y: 50, DY: -8, Precise: true})
	if ts.scroll != 1 {
		t.Fatalf("a cell of finger travel scrolled %d lines, want 1", ts.scroll)
	}

	ts.scroll = 0
	d.terminalScroll(ts, ui.ScrollEvent{X: 20, Y: 50, DY: -40, Precise: true})
	if ts.scroll != 2 {
		t.Fatalf("2.5 cells scrolled %d lines, want 2", ts.scroll)
	}
	d.terminalScroll(ts, ui.ScrollEvent{X: 20, Y: 50, DY: -8, Precise: true})
	if ts.scroll != 3 {
		t.Fatalf("the kept half cell did not carry over: %d lines, want 3", ts.scroll)
	}
}
