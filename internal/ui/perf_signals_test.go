package ui

import "testing"

// A drawer refresh moves only its own version: the sidebar, the page and the
// header stay where they are, so a transfer tick cannot reset the page.
func TestSidePanelRefreshOnly(t *testing.T) {
	d := newTestDesk(t)
	d.ensureViewSignals()
	page, nav, main := d.pageVer.Get(), d.navVer.Get(), d.ver.Get()
	panel := d.sidePanelVer.Get()
	d.bumpSidePanel()
	if d.sidePanelVer.Get() != panel+1 {
		t.Fatalf("side panel version = %d, want %d", d.sidePanelVer.Get(), panel+1)
	}
	if d.pageVer.Get() != page || d.navVer.Get() != nav || d.ver.Get() != main {
		t.Fatalf("drawer refresh moved other regions: page=%d nav=%d main=%d", d.pageVer.Get(), d.navVer.Get(), d.ver.Get())
	}
}

// A callback that arrives after the desk closed must not run: a terminal
// goroutine can outlive the window, and its UI write would touch a dead tree.
func TestClosedDeskIgnoresBackgroundUpdates(t *testing.T) {
	d := newTestDesk(t)
	d.shuttingDown.Store(true)
	ran := false
	d.update(func() { ran = true })
	if ran {
		t.Fatal("update ran on a closed desk")
	}
}
