package main

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestDetachedMergeInsertIndexFollowsOriginalOrder(t *testing.T) {
	d := &desk{tabs: []workTab{
		{ID: "a"},
		{ID: "b", Detached: true},
		{ID: "c"},
	}}
	d.detachedMergeTab = "b"
	tabs := d.mainTabs()
	if got := d.detachedMergeInsertIndex(tabs); got != 1 {
		t.Fatalf("insert index = %d, want 1", got)
	}

	d.detachedMergeTab = "missing"
	if got := d.detachedMergeInsertIndex(tabs); got != -1 {
		t.Fatalf("missing tab insert index = %d, want -1", got)
	}
}

func TestClampDetachedToWorkAreaKeepsFrameVisible(t *testing.T) {
	wa := mygo.Rectangle{X: 0, Y: 0, Width: 1600, Height: 1000}
	x, y := clampDetachedToWorkArea(1380, 772, 980, 680, wa)
	if x != 608 || y != 288 {
		t.Fatalf("clamped position = %d,%d, want 608,288", x, y)
	}

	x, y = clampDetachedToWorkArea(-80, -20, 980, 680, wa)
	if x != 0 || y != 0 {
		t.Fatalf("top-left clamp = %d,%d, want 0,0", x, y)
	}

	// A work area on a second monitor should clamp relative to its origin.
	wa = mygo.Rectangle{X: 1920, Y: 40, Width: 1280, Height: 960}
	x, y = clampDetachedToWorkArea(3300, 1000, 980, 680, wa)
	if x != 1920+1280-980-12 || y != 40+960-680-32 {
		t.Fatalf("second display clamp = %d,%d", x, y)
	}
}
