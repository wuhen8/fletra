package ui

import (
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func newScrollTestTerm(t *testing.T) (*termState, *captureTermWriter) {
	t.Helper()
	ts := newTermState()
	ts.emu.Resize(20, 4)
	ts.geom = termGeom{cellW: 8, cellH: 16, cols: 20, rows: 4}
	w := &captureTermWriter{}
	ts.shell = w
	return ts, w
}

func wheelUp(d *desk, ts *termState) {
	// TODO(mygo 1.0): terminalInput reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	d.terminalScroll(ts, ui.ScrollEvent{X: 20, Y: 50, DY: -60})
}

func TestTerminalWheelScrollsMainScrollback(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts, w := newScrollTestTerm(t)
	for i := 0; i < 12; i++ {
		ts.feed([]byte("line\r\n"))
	}
	wheelUp(d, ts)
	if ts.scroll == 0 {
		t.Fatal("wheel did not scroll the shell's scrollback")
	}
	if len(w.data) != 0 {
		t.Fatalf("wheel wrote %q to the shell", w.data)
	}
}

func TestAltScreenWheelDoesNotScrollMainScrollback(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts, _ := newScrollTestTerm(t)
	for i := 0; i < 12; i++ {
		ts.feed([]byte("line\r\n"))
	}
	ts.feed([]byte("\x1b[?1049h")) // tmux / vim enter the alternate screen
	wheelUp(d, ts)
	if ts.scroll != 0 {
		t.Fatalf("wheel scrolled the main scrollback while in the alternate screen: %d", ts.scroll)
	}
}

// xterm enables alternateScroll (1007) by default, so a wheel notch on a
// full-screen program that did not ask for the mouse becomes cursor keys.
func TestAltScreenWheelDefaultsToAlternateScroll(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts, w := newScrollTestTerm(t)
	ts.feed([]byte("\x1b[?1049h"))
	wheelUp(d, ts)
	if got := string(w.data); got != "\x1b[A\x1b[A\x1b[A" {
		t.Fatalf("default alternate scroll wrote %q, want three cursor-ups", got)
	}
}

func TestAltScreenWheelRespectsAlternateScrollOff(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts, w := newScrollTestTerm(t)
	ts.feed([]byte("\x1b[?1049h\x1b[?1007l"))
	wheelUp(d, ts)
	if len(w.data) != 0 {
		t.Fatalf("1007l should silence the wheel, got %q", w.data)
	}
}

func TestAltScreenWheelUsesAlternateScrollWhenEnabled(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts, w := newScrollTestTerm(t)
	ts.feed([]byte("\x1b[?1049h\x1b[?1007h"))
	wheelUp(d, ts)
	if ts.scroll != 0 {
		t.Fatalf("wheel scrolled local history: %d", ts.scroll)
	}
	if string(w.data) != "\x1b[A\x1b[A\x1b[A" {
		t.Fatalf("alternate scroll wrote %q, want three cursor-ups", w.data)
	}
}

func TestMouseReportingWheelIsForwarded(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts, w := newScrollTestTerm(t)
	ts.feed([]byte("\x1b[?1049h\x1b[?1000h\x1b[?1006h"))
	wheelUp(d, ts)
	if ts.scroll != 0 {
		t.Fatalf("wheel scrolled local history while the app asked for mouse events: %d", ts.scroll)
	}
	if got := string(w.data); got != "\x1b[<64;3;4M" {
		t.Fatalf("wheel forwarded %q, want an SGR wheel-up at col 3 row 4", got)
	}
}

func TestTypingWhileScrolledReturnsToLiveView(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts, w := newScrollTestTerm(t)
	ts.scroll = 5
	// TODO(mygo 1.0): terminalInput reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyEnter})
	if ts.scroll != 0 {
		t.Fatalf("typing kept the scroll offset %d", ts.scroll)
	}
	if string(w.data) != "\r" {
		t.Fatalf("Enter wrote %q", w.data)
	}
}

func TestTerminalInputGoesLive(t *testing.T) {
	cases := []struct {
		name string
		ev   ui.InputEvent
		live bool
	}{
		{"lone command", ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyUnknown, Code: ui.CodeSuperLeft, Mods: ui.Super}, false},
		{"command-c", ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyC, Code: ui.CodeKeyC, Mods: ui.Super}, false},
		{"command-a", ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyA, Code: ui.CodeKeyA, Mods: ui.Super}, false},
		{"command-f", ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyF, Code: ui.CodeKeyF, Mods: ui.Super}, false},
		{"command-v", ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyV, Code: ui.CodeKeyV, Mods: ui.Super}, true},
		{"ctrl-shift-c", ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyC, Code: ui.CodeKeyC, Mods: ui.Ctrl | ui.Shift}, false},
		{"ctrl-shift-a", ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyA, Code: ui.CodeKeyA, Mods: ui.Ctrl | ui.Shift}, true},
		{"ctrl-shift-v", ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyV, Code: ui.CodeKeyV, Mods: ui.Ctrl | ui.Shift}, true},
		{"ctrl-c", ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyC, Code: ui.CodeKeyC, Mods: ui.Ctrl}, true},
		{"empty text", ui.InputEvent{Kind: ui.InputText, Text: ""}, false},
		{"typed text", ui.InputEvent{Kind: ui.InputText, Text: "ls"}, true},
		{"enter", ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyEnter}, true},
	}
	for _, tc := range cases {
		if got := terminalInputGoesLive(tc.ev); got != tc.live {
			t.Errorf("%s: terminalInputGoesLive = %v, want %v", tc.name, got, tc.live)
		}
	}
}

func TestModifierKeyKeepsScrollback(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts, w := newScrollTestTerm(t)
	ts.scroll = 5
	// TODO(mygo 1.0): terminalInput reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyUnknown, Code: ui.CodeSuperLeft, Mods: ui.Super})
	if ts.scroll != 5 {
		t.Fatalf("a lone Command key moved the viewport to %d", ts.scroll)
	}
	if len(w.data) != 0 {
		t.Fatalf("a lone Command key wrote %q to the shell", w.data)
	}
}

func TestCopyShortcutKeepsScrollback(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.clipboardWrite = func(string) {} // no native clipboard in headless tests
	ts, w := newScrollTestTerm(t)
	// Give the emulator real history. selectionText refreshes the scrollback
	// boundary before copying; an empty emulator would clamp any test offset
	// to zero on its own and hide the behavior under test.
	for i := 0; i < 20; i++ {
		ts.feed([]byte("line\r\n"))
	}
	ts.syncScrollback()
	ts.scroll = 5
	ts.sel = termSelection{active: true, anchor: termPos{line: 0, x: 0}, focus: termPos{line: 0, x: 3}}
	// TODO(mygo 1.0): terminalInput reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyC, Code: ui.CodeKeyC, Mods: ui.Super})
	if ts.scroll != 5 {
		t.Fatalf("Cmd+C moved the viewport to %d", ts.scroll)
	}
	if len(w.data) != 0 {
		t.Fatalf("Cmd+C wrote %q to the shell", w.data)
	}
}

func TestCtrlCWithSelectionKeepsScrollback(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.clipboardWrite = func(string) {}
	ts, _ := newScrollTestTerm(t)
	for i := 0; i < 20; i++ {
		ts.feed([]byte("line\r\n"))
	}
	ts.syncScrollback()
	ts.scroll = 5
	ts.sel = termSelection{active: true, anchor: termPos{line: 0, x: 0}, focus: termPos{line: 0, x: 3}}
	// TODO(mygo 1.0): terminalInput reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyC, Code: ui.CodeKeyC, Mods: ui.Ctrl})
	if ts.scroll != 5 {
		t.Fatalf("Ctrl+C copy moved the viewport to %d", ts.scroll)
	}
}

func TestPasteShortcutCountsAsInput(t *testing.T) {
	if !terminalInputGoesLive(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyV, Code: ui.CodeKeyV, Mods: ui.Super}) {
		t.Fatal("Cmd+V should resume the live view")
	}
}

func TestScreenHistoryIsEmptyOnAltScreen(t *testing.T) {
	ts, _ := newScrollTestTerm(t)
	for i := 0; i < 12; i++ {
		ts.feed([]byte("old-line\r\n"))
	}
	if ts.screenHistory() == 0 {
		t.Fatal("main screen should report its scrollback")
	}
	ts.feed([]byte("\x1b[?1049h"))
	if got := ts.screenHistory(); got != 0 {
		t.Fatalf("alternate screen reported %d history lines", got)
	}
}

func TestCopyAllOnAltScreenCopiesVisibleScreen(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts, _ := newScrollTestTerm(t)
	for i := 0; i < 12; i++ {
		ts.feed([]byte("old-line\r\n"))
	}
	ts.feed([]byte("\x1b[?1049h"))
	ts.feed([]byte("tmux-line"))
	text := ts.fullText()
	if !strings.Contains(text, "tmux-line") {
		t.Fatalf("copy all missed the visible screen: %q", text)
	}
	if strings.Contains(text, "old-line") {
		t.Fatalf("copy all pulled in the pre-tmux history: %q", text)
	}
}

func TestLinkLookupOnAltScreenUsesVisibleScreen(t *testing.T) {
	ts, _ := newScrollTestTerm(t)
	for i := 0; i < 12; i++ {
		ts.feed([]byte("old-line\r\n"))
	}
	ts.feed([]byte("\x1b[?1049h"))
	ts.feed([]byte("\x1b]8;;https://example.com/alt\x1b\\click\x1b]8;;\x1b\\"))
	if got := termLinkAt(ts, termPos{line: 0, x: 1}); got != "https://example.com/alt" {
		t.Fatalf("link at the visible row = %q", got)
	}
}

func TestTerminalScrollReusesRowCanvases(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{
		Name: "scroll-perf", Address: "10.0.0.99", Port: 22,
		Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true,
	})
	d.reloadHosts()
	d.openHost(h.ID)
	ts := d.termFor(h.ID)
	ts.shell = &captureTermWriter{}
	for i := 0; i < 80; i++ {
		ts.feed([]byte("line " + strconv.Itoa(i) + "\r\n"))
	}
	d.status[h.ID] = "connected"

	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	rows := len(ts.frameRows)
	if rows < 6 {
		t.Fatalf("terminal laid out only %d rows", rows)
	}
	before := append([]*ui.Canvas(nil), ts.frameRows...)

	ts.scroll = 3
	frameT(d, tt)
	if got, want := ts.frameRows[0], before[rows-3]; got != want {
		t.Fatal("scrolling up did not move the existing top row canvas down")
	}
	if got, want := ts.frameRows[3], before[0]; got != want {
		t.Fatal("scrolling up repainted a row that only moved")
	}

	ts.scroll = 0
	frameT(d, tt)
	if got, want := ts.frameRows[0], before[0]; got != want {
		t.Fatal("scrolling back to live did not restore the row canvases")
	}
}
