package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestTrimTerminalFrameCachesReleasesHiddenOldest(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()

	d.screen = screenHost
	visible := newTermState()
	visible.frameRows = []*ui.Canvas{ui.NewCanvas(1, 1)}
	visible.frameRowPixW = 2048
	visible.frameRowPixH = 1080
	visible.frameValid = true
	visible.frameLastUsed = time.Now()
	d.terms["visible"] = visible
	d.currentSession = "visible"

	hidden := make([]*termState, 12)
	for i := range hidden {
		ts := newTermState()
		ts.frameRows = []*ui.Canvas{ui.NewCanvas(1, 1)}
		ts.frameRowPixW = 2048
		ts.frameRowPixH = 1080
		ts.frameValid = true
		ts.frameLastUsed = time.Now().Add(-time.Duration(i+1) * time.Minute)
		hidden[i] = ts
		d.terms["hidden-"+string(rune('a'+i))] = ts
	}
	d.trimTerminalFrameCaches()

	if visible.frameRows == nil {
		t.Fatal("visible terminal cache was released")
	}
	if hidden[11].frameRows != nil || hidden[10].frameRows != nil {
		t.Fatal("oldest hidden caches were not released")
	}
	if hidden[0].frameRows == nil {
		t.Fatal("newest hidden cache was released before older ones")
	}
	total := visible.frameCacheBytes()
	for _, ts := range hidden {
		total += ts.frameCacheBytes()
	}
	if total > terminalFrameCacheBudget {
		t.Fatalf("cache budget %d exceeded: %d", terminalFrameCacheBudget, total)
	}
}

func TestReleaseFrameCacheRebuildsOnNextDraw(t *testing.T) {
	ts := newTermState()
	ts.frameRows = []*ui.Canvas{ui.NewCanvas(1, 1)}
	ts.frameDirty = []bool{true}
	ts.frameValid = true
	ts.frameSnapshot = ts.emu.SnapshotActive()

	ts.releaseFrameCache()

	if ts.frameRows != nil || ts.frameDirty != nil || ts.frameValid || ts.frameSnapshot.W != 0 {
		t.Fatalf("cache fields after release: rows=%v dirty=%v valid=%v snapshot=%+v", ts.frameRows, ts.frameDirty, ts.frameValid, ts.frameSnapshot)
	}
}
