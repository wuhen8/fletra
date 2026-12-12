package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTerminalTypingDoesNotRebuildView(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ls := seedLocalSession(t, d)
	w := &fakeTermWriter{}
	ls.Term.shell = w
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	frameT(d, tt)
	if !ls.Term.handle.Valid() {
		t.Fatal("terminal canvas missing")
	}
	ls.Term.handle.Focus()
	frameT(d, tt)
	base := d.ver.Get()
	tt.Type("ls -la")
	if got := w.String(); got != "ls -la" {
		t.Fatalf("terminal got %q", got)
	}
	if d.ver.Get() != base {
		t.Fatalf("typing rebuilt the view: version %d -> %d", base, d.ver.Get())
	}
	base = d.ver.Get()
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyEnter)
	tt.Key(ui.Ctrl, ui.KeyC)
	if got := w.String(); got != "ls -la\t\r\x03" {
		t.Fatalf("terminal keys got %q", got)
	}
	if d.ver.Get() != base {
		t.Fatalf("terminal keys rebuilt the view: version %d -> %d", base, d.ver.Get())
	}

	// App shortcuts still act while the terminal holds the keyboard: they
	// change the screen at once instead of waiting for a later input.
	tt.Key(ui.Cmd, ui.KeyN)
	frameT(d, tt)
	if !d.hostModal || !tt.HasText("新建主机") {
		t.Fatalf("Cmd+N hostModal=%v texts=%q", d.hostModal, tt.Texts())
	}
}
