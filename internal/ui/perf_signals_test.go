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

// Typing in terminal search moves its result counter and highlighted rows,
// not the page around it: the search field must keep its focus and caret.
func TestSearchRefreshOnly(t *testing.T) {
	d := newTestDesk(t)
	d.ensureViewSignals()
	page, nav, main := d.pageVer.Get(), d.navVer.Get(), d.ver.Get()
	search := d.searchVer.Get()
	d.bumpSearch()
	if d.searchVer.Get() != search+1 {
		t.Fatalf("search version = %d, want %d", d.searchVer.Get(), search+1)
	}
	if d.pageVer.Get() != page || d.navVer.Get() != nav || d.ver.Get() != main {
		t.Fatalf("search refresh moved other regions: page=%d nav=%d main=%d", d.pageVer.Get(), d.navVer.Get(), d.ver.Get())
	}
}

// Typing in a dialog field rebuilds its body without rebuilding the page or
// the sidebar behind it.
func TestModalBodyRefreshOnly(t *testing.T) {
	d := newTestDesk(t)
	d.ensureViewSignals()
	page, nav, main := d.pageVer.Get(), d.navVer.Get(), d.ver.Get()
	body := d.modalBodyVer.Get()
	d.bumpModalBody()
	if d.modalBodyVer.Get() != body+1 {
		t.Fatalf("modal body version = %d, want %d", d.modalBodyVer.Get(), body+1)
	}
	if d.pageVer.Get() != page || d.navVer.Get() != nav || d.ver.Get() != main {
		t.Fatalf("modal body refresh moved other regions: page=%d nav=%d main=%d", d.pageVer.Get(), d.navVer.Get(), d.ver.Get())
	}
}
