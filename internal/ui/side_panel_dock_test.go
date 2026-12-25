package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Opening the right drawer docks it beside the terminal: the terminal keeps
// its left origin and row count, gives up columns at its right edge, and the
// user can trade more columns for panel width with the Split divider. This is
// the Motty-style dock, not an overlay.
func TestSidePanelDocksAndKeepsTerminalLeftEdge(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{
		Name: "dock", Address: "10.0.0.15", Port: 22,
		Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true,
	})
	d.reloadHosts()
	d.openHost(h.ID)
	ts := d.termFor(h.ID)
	ts.shell = shotTermWriter{}
	ts.emu.Write([]byte(strings.Repeat("0123456789", 8) + "\r\n"))
	d.status[h.ID] = "connected"
	d.hostStats[h.ID] = &hostStatsState{FetchedAt: time.Now(), Data: hostStats{
		Host: "dock", OS: "Linux", CPUModel: "Test CPU", CPUPct: 12.5,
		MemTotalKB: 4 << 20, MemUsedKB: 1 << 20, MemPct: 25,
	}}

	tt := ui.NewTester(d.rootView, 1400, 860)
	frameT(d, tt)
	before := ts.geom

	if err := clickT(d, tt, "主机概况"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if d.sidePanel != sidePanelStats {
		t.Fatalf("host overview drawer did not open: %q", d.sidePanel)
	}
	if !tt.HasText("CPU") {
		t.Fatalf("host overview is not visible: %q", tt.Texts())
	}
	if ts.geom.cols >= before.cols || ts.geom.rows != before.rows {
		t.Fatalf("docked panel should shrink columns, not rows: %dx%d -> %dx%d", before.cols, before.rows, ts.geom.cols, ts.geom.rows)
	}
	if ts.geom.offX != before.offX || ts.geom.offY != before.offY {
		t.Fatalf("terminal left origin moved with docked panel: (%.1f,%.1f) -> (%.1f,%.1f)", before.offX, before.offY, ts.geom.offX, ts.geom.offY)
	}

	split, ok := tt.AccessByRole(ui.RoleSplitter, "")
	if !ok {
		t.Fatal("right dock splitter not found")
	}
	openWidth := d.sidePanelWidth
	openCols := ts.geom.cols
	cx, cy := split.Bounds.X+split.Bounds.W/2, split.Bounds.Y+split.Bounds.H/2
	tt.Press(ui.Point{X: cx, Y: cy}, 0)
	frameT(d, tt)
	tt.MoveTo(ui.Point{X: cx - 60, Y: cy})
	frameT(d, tt)
	tt.Release(ui.Point{X: cx - 60, Y: cy})
	frameT(d, tt)
	if d.sidePanelWidth <= openWidth {
		t.Fatalf("dragging splitter left did not widen panel: %.1f -> %.1f", openWidth, d.sidePanelWidth)
	}
	if ts.geom.cols >= openCols {
		t.Fatalf("widening the dock should reduce terminal columns: %d -> %d", openCols, ts.geom.cols)
	}
	if ts.geom.offX != before.offX || ts.geom.offY != before.offY {
		t.Fatalf("terminal left origin moved while resizing dock: (%.1f,%.1f) -> (%.1f,%.1f)", before.offX, before.offY, ts.geom.offX, ts.geom.offY)
	}

	if err := clickT(d, tt, "收起侧栏"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if d.sidePanel != "" {
		t.Fatalf("host overview drawer did not close: %q", d.sidePanel)
	}
	if ts.geom.cols != before.cols || ts.geom.rows != before.rows {
		t.Fatalf("terminal did not get its columns back after closing dock: %dx%d -> %dx%d", before.cols, before.rows, ts.geom.cols, ts.geom.rows)
	}
	if ts.geom.offX != before.offX || ts.geom.offY != before.offY {
		t.Fatalf("terminal left origin moved after closing dock: (%.1f,%.1f) -> (%.1f,%.1f)", before.offX, before.offY, ts.geom.offX, ts.geom.offY)
	}
}
