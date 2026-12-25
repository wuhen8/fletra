package ui

import "testing"

func TestWindowMinimumFollowsChrome(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.screen = screenHost
	if w, h := d.windowMinimum(); w != 360 || h != 260 {
		t.Fatalf("terminal-only minimum = %dx%d, want 360x260", w, h)
	}
	d.sidePanel = sidePanelFiles
	if w, h := d.windowMinimum(); w != 580 || h != 440 {
		t.Fatalf("docked drawer minimum = %dx%d, want 580x440", w, h)
	}
	d.sidePanel = ""
	d.screen = screenSettings
	if w, h := d.windowMinimum(); w != 760 || h != 540 {
		t.Fatalf("settings minimum = %dx%d, want 760x540", w, h)
	}
}
