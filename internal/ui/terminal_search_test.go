package ui

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTerminalCtrlFReachesShell(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts := newTermState()
	ts.emu.Resize(20, 4)
	ts.geom = termGeom{cols: 20, rows: 4}
	w := &captureTermWriter{}
	ts.shell = w

	// TODO(mygo 1.0): terminalInput reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyF, Mods: ui.Ctrl})
	if ts.search.active {
		t.Fatal("plain Ctrl+F opened the search bar")
	}
	if string(w.data) != "\x06" {
		t.Fatalf("plain Ctrl+F wrote %q, want 0x06 (forward-char / page-down)", w.data)
	}
}

func TestTerminalSearchChordOpensSearch(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts := newTermState()
	ts.emu.Resize(20, 4)
	ts.geom = termGeom{cols: 20, rows: 4}
	w := &captureTermWriter{}
	ts.shell = w

	mods := ui.Ctrl | ui.Shift
	if runtime.GOOS == "darwin" {
		mods = ui.Super
	}
	// TODO(mygo 1.0): terminalInput reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	d.terminalInput(ts, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyF, Mods: mods})
	if !ts.search.active {
		t.Fatal("search chord did not open the search bar")
	}
	if len(w.data) != 0 {
		t.Fatalf("search chord wrote %q to the shell", w.data)
	}
}

func TestTerminalSearchRegexAndCase(t *testing.T) {
	ts, _ := newScrollTestTerm(t)
	ts.feed([]byte("foo123 bar\r\nFOO bar\r\n"))
	ts.search.query = `foo\d+`
	ts.search.regex = true
	ts.rebuildSearch()
	if len(ts.search.matches) != 1 {
		t.Fatalf("regex matches = %d, want 1", len(ts.search.matches))
	}
	ts.search.query = "FOO"
	ts.search.regex = false
	ts.search.caseSensitive = false
	ts.rebuildSearch()
	if len(ts.search.matches) != 2 {
		t.Fatalf("case-insensitive matches = %d, want 2", len(ts.search.matches))
	}
	ts.search.caseSensitive = true
	ts.rebuildSearch()
	if len(ts.search.matches) != 1 {
		t.Fatalf("case-sensitive matches = %d, want 1", len(ts.search.matches))
	}
}

func TestTerminalSearchSpansSoftWrap(t *testing.T) {
	ts, _ := newScrollTestTerm(t)
	ts.emu.Resize(10, 4)
	ts.feed([]byte("abcdefghijXXXX"))
	ts.search.active = true
	ts.search.query = "hijXXXX"
	ts.rebuildSearch()
	if len(ts.search.matches) != 1 {
		t.Fatalf("matches = %d, want 1", len(ts.search.matches))
	}
	m := ts.search.matches[0]
	if m.line != 0 || m.startCol != 7 {
		t.Fatalf("match = %+v, want line 0 col 7", m)
	}
	if len(ts.search.byLine[0]) != 1 || len(ts.search.byLine[1]) != 1 {
		t.Fatalf("segments = %d/%d, want 1/1", len(ts.search.byLine[0]), len(ts.search.byLine[1]))
	}
	if hit, _ := ts.searchAt(0, 7); !hit {
		t.Fatal("first row not highlighted")
	}
	if hit, _ := ts.searchAt(1, 0); !hit {
		t.Fatal("second row not highlighted")
	}
}
