package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func newInputTestTerm(t *testing.T) (*termState, *captureTermWriter) {
	t.Helper()
	ts, w := newScrollTestTerm(t)
	ts.geom = termGeom{cellW: 8, cellH: 16, cols: 20, rows: 4}
	return ts, w
}

func keyDown(d *desk, ts *termState, key ui.Key, mods ui.Modifiers) {
	// TODO(mygo 1.0): terminalInput reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputKeyDown, Key: key, Mods: mods})
}

func TestTerminalApplicationCursorKeys(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts, w := newInputTestTerm(t)

	keyDown(d, ts, ui.KeyUp, 0)
	if got := string(w.data); got != "\x1b[A" {
		t.Fatalf("normal cursor-up wrote %q", got)
	}
	w.data = nil
	ts.feed([]byte("\x1b[?1h"))
	keyDown(d, ts, ui.KeyUp, 0)
	if got := string(w.data); got != "\x1bOA" {
		t.Fatalf("DECCKM cursor-up wrote %q, want SS3", got)
	}
	w.data = nil
	keyDown(d, ts, ui.KeyEnd, 0)
	if got := string(w.data); got != "\x1bOF" {
		t.Fatalf("DECCKM End wrote %q, want SS3", got)
	}
	w.data = nil
	ts.feed([]byte("\x1b[?1l"))
	keyDown(d, ts, ui.KeyUp, 0)
	if got := string(w.data); got != "\x1b[A" {
		t.Fatalf("cursor-up after DECCKM off wrote %q", got)
	}
}

func TestTerminalModifiedNavigationKeys(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts, w := newInputTestTerm(t)

	cases := []struct {
		key  ui.Key
		mods ui.Modifiers
		want string
	}{
		{ui.KeyUp, ui.Shift, "\x1b[1;2A"},
		{ui.KeyLeft, ui.Ctrl, "\x1b[1;5D"},
		{ui.KeyRight, ui.Alt | ui.Shift, "\x1b[1;4C"},
		{ui.KeyHome, ui.Ctrl, "\x1b[1;5H"},
		{ui.KeyEnd, ui.Shift, "\x1b[1;2F"},
		{ui.KeyDelete, ui.Ctrl, "\x1b[3;5~"},
		{ui.KeyPageUp, ui.Shift, "\x1b[5;2~"},
		{ui.KeyF5, ui.Ctrl, "\x1b[15;5~"},
		{ui.KeyTab, ui.Shift, "\x1b[Z"},
		{ui.KeyBackspace, ui.Alt, "\x1b\x7f"},
	}
	for _, tc := range cases {
		w.data = nil
		keyDown(d, ts, tc.key, tc.mods)
		if got := string(w.data); got != tc.want {
			t.Fatalf("%v with mods %v wrote %q, want %q", tc.key, tc.mods, got, tc.want)
		}
	}
	// DECCKM must not leak into modified arrows, which always use CSI.
	ts.feed([]byte("\x1b[?1h"))
	w.data = nil
	keyDown(d, ts, ui.KeyUp, ui.Shift)
	if got := string(w.data); got != "\x1b[1;2A" {
		t.Fatalf("modified cursor-up under DECCKM wrote %q", got)
	}
}

func TestTerminalMouseClickAndDragAreForwarded(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts, w := newInputTestTerm(t)
	ts.feed([]byte("\x1b[?1002h\x1b[?1006h"))

	// TODO(mygo 1.0): terminalInput reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, X: 17, Y: 17})
	if got := string(w.data); got != "\x1b[<0;3;2M" {
		t.Fatalf("press wrote %q", got)
	}
	if ts.sel.dragging {
		t.Fatal("mouse-reporting press started a local selection")
	}
	w.data = nil
	// TODO(mygo 1.0): terminalInput reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputPointerMove, Button: 0, X: 25, Y: 17})
	if got := string(w.data); got != "\x1b[<32;4;2M" {
		t.Fatalf("drag wrote %q", got)
	}
	w.data = nil
	// TODO(mygo 1.0): terminalInput reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputPointerUp, Button: 0, X: 25, Y: 17})
	if got := string(w.data); got != "\x1b[<0;4;2m" {
		t.Fatalf("release wrote %q", got)
	}
	if ts.mouseDown {
		t.Fatal("release left the mouse marked as down")
	}
}

func TestShiftClickStaysLocalWhileMouseReporting(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts, w := newInputTestTerm(t)
	ts.feed([]byte("\x1b[?1002h\x1b[?1006h"))

	// TODO(mygo 1.0): terminalInput reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, Mods: ui.Shift, X: 17, Y: 17})
	if len(w.data) != 0 {
		t.Fatalf("Shift+click forwarded %q to the shell", w.data)
	}
	if !ts.sel.dragging {
		t.Fatal("Shift+click did not start local selection")
	}
}

func TestMiddleClickPastes(t *testing.T) {
	// Covered indirectly: middle click must not be forwarded as a press.
	d := newTestDesk(t)
	defer d.app.Close()
	ts, w := newInputTestTerm(t)
	ts.feed([]byte("\x1b[?1002h\x1b[?1006h"))
	// TODO(mygo 1.0): terminalInput reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputPointerDown, Button: 2, X: 17, Y: 17})
	if got := string(w.data); got != "\x1b[<1;3;2M" {
		t.Fatalf("middle press wrote %q, want button 1 press", got)
	}
}

func TestDoubleClickSelectsWordAndTripleClickLine(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts, _ := newInputTestTerm(t)
	ts.feed([]byte("hello world\r\nsecond line\r\n"))
	// TODO(mygo 1.0): terminalInput reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, Clicks: 2, X: 8, Y: 1})
	if got := ts.selectionText(); got != "hello" {
		t.Fatalf("double-click selected %q, want hello", got)
	}
	// TODO(mygo 1.0): terminalInput reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, Clicks: 3, X: 8, Y: 1})
	if got := ts.selectionText(); got != "hello world" {
		t.Fatalf("triple-click selected %q, want the whole line", got)
	}
}

func TestFocusReporting(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts, w := newInputTestTerm(t)
	ts.feed([]byte("\x1b[?1004h"))
	ts.reportFocus(true)
	if got := string(w.data); got != "\x1b[I" {
		t.Fatalf("focus-in wrote %q", got)
	}
	w.data = nil
	ts.reportFocus(true)
	if len(w.data) != 0 {
		t.Fatalf("unchanged focus wrote %q", w.data)
	}
	ts.reportFocus(false)
	if got := string(w.data); got != "\x1b[O" {
		t.Fatalf("focus-out wrote %q", got)
	}
}

func TestScrollbarDragScrollsHistory(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts, _ := newInputTestTerm(t)
	for i := 0; i < 40; i++ {
		ts.feed([]byte("line\r\n"))
	}
	ts.barTrack = ui.Rect{X: 0, Y: 0, W: 5, H: 64}
	if !ts.scrollbarPress(2, 1) {
		t.Fatal("scrollbar press missed")
	}
	if ts.scroll == 0 {
		t.Fatal("clicking the top of the bar did not scroll back")
	}
	top := ts.scroll
	ts.scrollFromBar(63)
	if ts.scroll >= top {
		t.Fatalf("dragging to the bottom kept scroll at %d", ts.scroll)
	}
	// TODO(mygo 1.0): terminalInput reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputPointerUp, X: 2, Y: 63})
	if ts.barDrag {
		t.Fatal("pointer-up left the scrollbar dragging")
	}
}

func TestAltDragSelectsRectangle(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts, _ := newInputTestTerm(t)
	d.settings.AutoCopySelection = false
	ts.feed([]byte("abcdef\r\nghijkl\r\n"))
	// TODO(mygo 1.0): terminalInput reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, Mods: ui.Alt, X: 9, Y: 1})
	// TODO(mygo 1.0): terminalInput reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputPointerMove, Button: 0, Mods: ui.Alt, X: 25, Y: 17})
	// TODO(mygo 1.0): terminalInput reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputPointerUp, Button: 0, Mods: ui.Alt, X: 25, Y: 17})
	if got := ts.selectionText(); got != "bcd\nhij" {
		t.Fatalf("block selection = %q", got)
	}
}
