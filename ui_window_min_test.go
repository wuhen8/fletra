package main

import "testing"

func TestWindowMinimumFollowsChrome(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.screen = screenHost
	d.leftCollapsed = true
	if w, h := d.windowMinimum(); w != 360 || h != 300 {
		t.Fatalf("terminal-only minimum = %dx%d, want 360x300", w, h)
	}
	d.leftCollapsed = false
	if w, h := d.windowMinimum(); w != 608 || h != 300 {
		t.Fatalf("left sidebar minimum = %dx%d, want 608x300", w, h)
	}
	d.sidePanel = sidePanelFiles
	if w, h := d.windowMinimum(); w != 868 || h != 440 {
		t.Fatalf("docked drawer minimum = %dx%d, want 868x440", w, h)
	}
	d.leftCollapsed = true
	if w, h := d.windowMinimum(); w != 620 || h != 440 {
		t.Fatalf("docked drawer with collapsed left minimum = %dx%d, want 620x440", w, h)
	}
	d.sidePanel = ""
	d.screen = screenSettings
	if w, h := d.windowMinimum(); w != 760 || h != 540 {
		t.Fatalf("settings minimum = %dx%d, want 760x540", w, h)
	}
}
