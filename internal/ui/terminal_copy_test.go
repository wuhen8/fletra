package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

type captureTermWriter struct {
	data []byte
}

func (w *captureTermWriter) Write(p []byte) error {
	w.data = append(w.data, p...)
	return nil
}

func (w *captureTermWriter) Resize(int, int) error { return nil }

func TestTerminalCopyClearsSelectionAndSecondCtrlCInterrupts(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	var copied string
	d.clipboardWrite = func(text string) { copied = text }
	ts := newTermState()
	ts.emu.Resize(20, 4)
	ts.geom = termGeom{cols: 20, rows: 4}
	ts.emu.Write([]byte("hello"))
	ts.sel = termSelection{active: true, anchor: termPos{line: 0, x: 0}, focus: termPos{line: 0, x: 4}}
	w := &captureTermWriter{}
	ts.shell = w

	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyC, Mods: ui.Ctrl})
	if ts.sel.active {
		t.Fatal("selection still active after copy")
	}
	if copied != "hello" {
		t.Fatalf("clipboard = %q, want hello", copied)
	}
	if len(w.data) != 0 {
		t.Fatalf("first Ctrl+C wrote %q, want copy only", w.data)
	}

	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyC, Mods: ui.Ctrl})
	if string(w.data) != "\x03" {
		t.Fatalf("second Ctrl+C wrote %q, want SIGINT", w.data)
	}
}

func TestTerminalSelectionTextJoinsSoftWrappedLines(t *testing.T) {
	ts := newTermState()
	ts.emu.Resize(10, 4)
	ts.geom = termGeom{cols: 10, rows: 4}
	ts.emu.Write([]byte(strings.Repeat("x", 20)))
	ts.sel = termSelection{active: true, anchor: termPos{line: 0, x: 0}, focus: termPos{line: 1, x: 9}}
	if got := ts.selectionText(); got != strings.Repeat("x", 20) {
		t.Fatalf("selectionText = %q, want soft-wrapped text without newline", got)
	}

	hard := newTermState()
	hard.emu.Resize(10, 4)
	hard.geom = termGeom{cols: 10, rows: 4}
	hard.emu.Write([]byte("abc\r\ndef"))
	hard.sel = termSelection{active: true, anchor: termPos{line: 0, x: 0}, focus: termPos{line: 1, x: 2}}
	if got := hard.selectionText(); got != "abc\ndef" {
		t.Fatalf("selectionText = %q, want hard newline preserved", got)
	}
}

func TestTerminalAutoCopyClearsSelectionOnPointerUp(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	var copied string
	d.clipboardWrite = func(text string) { copied = text }
	d.settings.AutoCopySelection = true
	ts := newTermState()
	ts.emu.Resize(20, 4)
	ts.geom = termGeom{cellW: 8, cellH: 16, cols: 20, rows: 4}
	ts.emu.Write([]byte("select"))
	ts.sel = termSelection{
		active: true, dragging: true,
		anchor: termPos{line: 0, x: 0}, focus: termPos{line: 0, x: 5},
	}
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputPointerUp, X: 40, Y: 8, Button: 0})
	if ts.sel.active || ts.sel.dragging {
		t.Fatal("copy-on-select should finish and clear the selection on mouse up")
	}
	if copied != "select" {
		t.Fatalf("clipboard = %q, want select", copied)
	}
}

func TestTerminalFullCopyIncludesScrollback(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	var copied string
	d.clipboardWrite = func(text string) { copied = text }
	ts := newTermState()
	ts.emu.Resize(20, 4)
	ts.geom = termGeom{cols: 20, rows: 4}
	for i := 0; i < 20; i++ {
		fmt.Fprintf(ts.emu, "line-%02d\r\n", i)
	}
	if ts.emu.ScrollbackLen() == 0 {
		t.Fatal("test needs scrollback")
	}
	if visible := ts.emu.String(); strings.Contains(visible, "line-00") {
		t.Fatalf("line-00 should have scrolled off screen: %q", visible)
	}
	d.copyTerminalText(ts)
	if !strings.Contains(copied, "line-00") || !strings.Contains(copied, "line-19") {
		t.Fatalf("copy-all did not include the whole buffer: %q", copied)
	}
}

func TestTerminalSelectAllIncludesScrollback(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts := newTermState()
	ts.emu.Resize(20, 4)
	ts.geom = termGeom{cols: 20, rows: 4}
	history := 0
	for i := 0; i < 20; i++ {
		fmt.Fprintf(ts.emu, "line-%02d\r\n", i)
	}
	history = ts.emu.ScrollbackLen()
	ts.geom.history = history
	d.terminalCommand(ts, "selectAll")
	text := ts.selectionText()
	if !strings.Contains(text, "line-00") || !strings.Contains(text, "line-19") {
		t.Fatalf("select-all did not select the whole buffer: %q", text)
	}
}

func TestTerminalDragSelectionScrollsPastTop(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts := newTermState()
	ts.emu.Resize(10, 4)
	ts.geom = termGeom{cellW: 8, cellH: 16, cols: 10, rows: 4}
	for i := 0; i < 30; i++ {
		fmt.Fprintf(ts.emu, "line-%02d\r\n", i)
	}
	history := ts.emu.ScrollbackLen()
	ts.lastHistory = history
	ts.geom.history = history
	// Start at the bottom-right cell of the live screen, then drag above the
	// terminal canvas. The viewport must move into scrollback and the endpoint
	// must follow the top edge instead of becoming stuck on the last screen.
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputPointerDown, X: 76, Y: 56, Button: 0})
	d.terminalInput(ts, ui.InputEvent{Kind: inputPointerMove, X: 4, Y: -8, Button: 0})
	d.terminalInput(ts, ui.InputEvent{Kind: inputPointerMove, X: 4, Y: -8, Button: 0})
	if ts.scroll == 0 {
		t.Fatalf("drag above the viewport did not scroll: %+v", ts.sel)
	}
	if !ts.sel.active || ts.sel.focus.line >= history {
		t.Fatalf("selection endpoint stayed on the live screen: sel=%+v history=%d", ts.sel, history)
	}
	text := ts.selectionText()
	if !strings.Contains(text, "line-26") || !strings.Contains(text, "line-29") {
		t.Fatalf("selection did not span scrollback and live screen: %q scroll=%d history=%d sel=%+v", text, ts.scroll, history, ts.sel)
	}
}

func TestTerminalWheelWhileDraggingExtendsSelection(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts := newTermState()
	ts.emu.Resize(10, 4)
	ts.geom = termGeom{cellW: 8, cellH: 16, cols: 10, rows: 4}
	for i := 0; i < 30; i++ {
		fmt.Fprintf(ts.emu, "line-%02d\r\n", i)
	}
	history := ts.emu.ScrollbackLen()
	ts.lastHistory = history
	ts.geom.history = history
	ts.sel = termSelection{
		active: true, dragging: true,
		anchor: termPos{line: history + 1, x: 3}, focus: termPos{line: history + 1, x: 3},
		pointerRow: 1, pointerCol: 3,
	}
	d.terminalScroll(ts, ui.ScrollEvent{X: 24, Y: 24, DY: -60})
	if ts.scroll != 1 {
		t.Fatalf("wheel did not scroll while dragging: scroll=%d", ts.scroll)
	}
	if !ts.sel.active || ts.sel.focus.line != history {
		t.Fatalf("selection endpoint did not follow the wheel: %+v history=%d", ts.sel, history)
	}
}

func TestTerminalSelectionSnapsWideCharacter(t *testing.T) {
	ts := newTermState()
	ts.emu.Resize(10, 4)
	ts.geom = termGeom{cols: 10, rows: 4}
	ts.emu.Write([]byte("中A"))
	// The second cell of a wide character is an empty placeholder. Starting a
	// selection there must still include the whole character.
	ts.sel = termSelection{
		active: true,
		anchor: termPos{line: 0, x: 1},
		focus:  termPos{line: 0, x: 2},
	}
	if got := ts.selectionText(); got != "中A" {
		t.Fatalf("selectionText = %q, want 中A", got)
	}
	if !ts.selected(0, 0) {
		t.Fatal("wide character leading cell was not selected")
	}
}

func TestTerminalSelectionHoldsViewportAgainstOutput(t *testing.T) {
	ts := newTermState()
	ts.emu.Resize(10, 4)
	ts.geom = termGeom{cellW: 8, cellH: 16, cols: 10, rows: 4}
	for i := 0; i < 20; i++ {
		fmt.Fprintf(ts.emu, "line-%02d\r\n", i)
	}
	history := ts.emu.ScrollbackLen()
	ts.lastHistory = history
	ts.geom.history = history
	ts.sel = termSelection{
		active: true, dragging: true,
		anchor: termPos{line: history + 1, x: 0},
		focus:  termPos{line: history + 1, x: 4},
	}
	// A new line pushes the viewport. The selection still covers the same
	// buffer lines, so the view must scroll back by one line instead of
	// letting the highlight move with the live screen.
	fmt.Fprintf(ts.emu, "line-20\r\n")
	if got := ts.syncScrollback(); got != history+1 {
		t.Fatalf("history = %d, want %d", got, history+1)
	}
	if ts.scroll != 1 {
		t.Fatalf("scroll = %d, want 1 to hold the selected line", ts.scroll)
	}
	if top := ts.geom.history - ts.geom.scroll; top != history {
		t.Fatalf("viewport top = %d, want held at %d", top, history)
	}
}

func TestTerminalCopyUsesFreshScrollbackBoundary(t *testing.T) {
	ts := newTermState()
	ts.emu.Resize(10, 4)
	ts.geom = termGeom{cols: 10, rows: 4}
	for i := 0; i < 8; i++ {
		fmt.Fprintf(ts.emu, "line-%02d\r\n", i)
	}
	// Simulate output arriving after the last paint: the paint's history
	// offset is stale, and copying must refresh it before reading cells.
	ts.geom.history = 0
	ts.sel = termSelection{
		active: true,
		anchor: termPos{line: 0, x: 0},
		focus:  termPos{line: 0, x: 6},
	}
	if got := ts.selectionText(); got != "line-00" {
		t.Fatalf("selectionText with stale history = %q, want line-00", got)
	}
}

func TestTerminalEdgeDragStepsOncePerEntry(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.clipboardWrite = func(string) {}
	ts := newTermState()
	ts.emu.Resize(10, 4)
	ts.geom = termGeom{cellW: 8, cellH: 16, cols: 10, rows: 4}
	for i := 0; i < 30; i++ {
		fmt.Fprintf(ts.emu, "line-%02d\r\n", i)
	}
	history := ts.emu.ScrollbackLen()
	ts.lastHistory = history
	ts.geom.history = history
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputPointerDown, X: 76, Y: 56, Button: 0})
	d.terminalInput(ts, ui.InputEvent{Kind: inputPointerMove, X: 4, Y: -8, Button: 0})
	first := ts.scroll
	d.terminalInput(ts, ui.InputEvent{Kind: inputPointerMove, X: 4, Y: -8, Button: 0})
	if ts.scroll != first {
		t.Fatalf("second move at the same edge stepped again: first=%d now=%d", first, ts.scroll)
	}
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputPointerUp, X: 4, Y: -8, Button: 0})
	if ts.scroll != first {
		t.Fatalf("pointer up stepped again: first=%d now=%d", first, ts.scroll)
	}
}

func TestTerminalCopyRequestsRepaintToClearHighlight(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	var copied string
	d.clipboardWrite = func(text string) { copied = text }
	ts := newTermState()
	ts.emu.Resize(20, 4)
	ts.emu.Write([]byte("ready\x1b[2 q"))
	ts.shell = &captureTermWriter{}

	shown := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		ui.Show(shown, func() {
			d.terminalCanvasBox("term", ts, func(ui.InputEvent) {})
		})
	}, 600, 400)
	shown.Set(true)
	tt.Frame()
	if ts.geom.cellW <= 0 || ts.geom.cellH <= 0 {
		t.Fatal("terminal grid not laid out")
	}
	for range 4 {
		tt.Frame()
	}
	if tt.FrameRequested() {
		t.Fatal("terminal not at rest before copy")
	}
	ts.sel = termSelection{
		active: true,
		anchor: termPos{line: 0, x: 0},
		focus:  termPos{line: 0, x: 4},
	}
	d.requestTerminalFrame(ts)
	for range 4 {
		tt.Frame()
	}
	if tt.FrameRequested() {
		t.Fatal("terminal not at rest after showing selection")
	}
	d.copyTerminalText(ts)
	if ts.sel.active {
		t.Fatal("selection still active after copy")
	}
	if copied != "ready" {
		t.Fatalf("clipboard = %q, want ready", copied)
	}
	if !tt.FrameRequested() {
		t.Fatal("copy cleared the selection without requesting a repaint")
	}
}

func TestTerminalMenuPasteWritesWithoutExtraClick(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h, err := NewHosts(d.app).Save(HostInput{Name: "term", Address: "127.0.0.1", Port: 22, Username: "root", AuthMode: AuthAuto})
	if err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	d.ensureHostTab(h.ID)
	ts := d.termFor(h.ID)
	w := &recordingTermWriter{}
	ts.shell = w
	ts.emu.Write([]byte("ready\n"))
	d.clipboardRead = func() (string, error) { return "echo PASTED", nil }
	d.openHost(h.ID)
	tt := ui.NewTester(d.rootView, 1200, 820)
	frameT(d, tt)
	rect, ok := tt.Find("主机终端 term")
	if !ok {
		t.Fatalf("terminal canvas missing: %v", tt.Texts())
	}
	tt.RightClickAt(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
	if !tt.HasText("粘贴") {
		t.Fatalf("terminal menu missing paste: %v", tt.Texts())
	}
	if err := tt.Click("粘贴"); err != nil {
		t.Fatal(err)
	}
	if got := w.text(); got != "echo PASTED" {
		t.Fatalf("pasted input = %q, want echo PASTED", got)
	}
}

func TestTerminalRightClickPasteSkipsMenu(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.settings.RightClickPaste = true
	h, err := NewHosts(d.app).Save(HostInput{Name: "term", Address: "127.0.0.1", Port: 22, Username: "root", AuthMode: AuthAuto})
	if err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	d.ensureHostTab(h.ID)
	ts := d.termFor(h.ID)
	w := &recordingTermWriter{}
	ts.shell = w
	ts.emu.Write([]byte("ready\n"))
	d.clipboardRead = func() (string, error) { return "echo DIRECT", nil }
	d.openHost(h.ID)
	tt := ui.NewTester(d.rootView, 1200, 820)
	frameT(d, tt)
	rect, ok := tt.Find("主机终端 term")
	if !ok {
		t.Fatalf("terminal canvas missing: %v", tt.Texts())
	}
	tt.RightClickAt(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
	if got := w.text(); got != "echo DIRECT" {
		t.Fatalf("right-click paste = %q, want echo DIRECT", got)
	}
	if tt.HasText("复制全部") || tt.HasText("标签视图") {
		t.Fatalf("right-click paste opened terminal menu: %v", tt.Texts())
	}
}
