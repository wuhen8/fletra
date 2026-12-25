package ui

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBottomDockResizeAppliesToCommandAndBlockPanels(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.dockHeight = defaultDockHeight
	h := saveHost(t, d.app, HostInput{Name: "dock-host", Address: "10.0.0.40", Port: 22, AuthMode: AuthAuto})
	d.reloadHosts()
	d.openHost(h.ID)
	d.status[h.ID] = "connected"
	d.termFor(h.ID).shell = &recordingTermWriter{}
	d.settings.CommandBlocks = []CommandBlock{
		{ID: "cmd_disk", Name: "磁盘", Command: "df -h"},
		{ID: "cmd_mem", Name: "内存", Command: "free -h"},
	}
	tt := ui.NewTester(d.rootView, 1200, 820)
	frameT(d, tt)

	if err := clickT(d, tt, "展开命令输入"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	panel, ok := tt.Find("底栏面板")
	if !ok {
		t.Fatal("command dock panel not found")
	}
	handle, ok := tt.Find("调整底栏高度")
	if !ok {
		t.Fatal("dock resize handle not found")
	}
	before := d.dockHeight
	cx, cy := handle.X+handle.W/2, handle.Y+handle.H/2
	tt.Press(ui.Point{X: cx, Y: cy}, 0)
	frameT(d, tt)
	tt.MoveTo(ui.Point{X: cx, Y: cy - 10})
	frameT(d, tt)
	if got := d.dockHeight - before; math.Abs(float64(got-10)) > 1.5 {
		t.Fatalf("first dock drag step: delta=%.1f want 10", got)
	}
	tt.MoveTo(ui.Point{X: cx, Y: cy - 30})
	frameT(d, tt)
	if got := d.dockHeight - before; math.Abs(float64(got-30)) > 1.5 {
		t.Fatalf("second dock drag step accumulated drift: delta=%.1f want 30", got)
	}
	tt.MoveTo(ui.Point{X: cx, Y: cy - 40})
	frameT(d, tt)
	tt.Release(ui.Point{X: cx, Y: cy - 40})
	frameT(d, tt)
	if got := d.dockHeight - before; math.Abs(float64(got-40)) > 1.5 {
		t.Fatalf("dock height did not track pointer: delta=%.1f want 40", got)
	}
	resized, ok := tt.Find("底栏面板")
	if !ok || resized.H <= panel.H+20 {
		t.Fatalf("command panel did not follow dock: before=%.1f after=%.1f", panel.H, resized.H)
	}

	if err := clickT(d, tt, "展开代码块"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	blocks, ok := tt.Find("底栏面板")
	if !ok {
		t.Fatal("code block dock panel not found")
	}
	if math.Abs(float64(blocks.H-resized.H)) > 2 {
		t.Fatalf("shared dock height differs: command=%.1f blocks=%.1f", resized.H, blocks.H)
	}
	handle, ok = tt.Find("调整底栏高度")
	if !ok {
		t.Fatal("dock resize handle missing from code block panel")
	}
	before = d.dockHeight
	cx, cy = handle.X+handle.W/2, handle.Y+handle.H/2
	tt.Press(ui.Point{X: cx, Y: cy}, 0)
	frameT(d, tt)
	tt.MoveTo(ui.Point{X: cx, Y: cy - 30})
	frameT(d, tt)
	tt.Release(ui.Point{X: cx, Y: cy - 30})
	frameT(d, tt)
	if d.dockHeight <= before {
		t.Fatalf("code block dock did not resize: before=%.1f after=%.1f", before, d.dockHeight)
	}
	enlarged, ok := tt.Find("底栏面板")
	if !ok || enlarged.H <= blocks.H+10 {
		t.Fatalf("code block panel did not follow dock: before=%.1f after=%.1f", blocks.H, enlarged.H)
	}
}

func TestDockHeightDefaultsAndClamps(t *testing.T) {
	d := &desk{}
	if got := d.dockAreaHeight(); got != defaultDockHeight {
		t.Fatalf("default dock height = %.1f", got)
	}
	d.dockHeight = 100
	if got := d.dockAreaHeight(); got != minDockHeight {
		t.Fatalf("minimum dock height = %.1f", got)
	}
	d.dockHeight = 999
	if got := d.dockAreaHeight(); got != maxDockHeight {
		t.Fatalf("maximum dock height = %.1f", got)
	}
}

func TestTerminalFillsWindowWithoutBorder(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "corner-host", Address: "10.0.0.41", Port: 22, AuthMode: AuthAuto})
	d.reloadHosts()
	d.openHost(h.ID)
	d.status[h.ID] = "connected"
	d.termFor(h.ID).shell = &recordingTermWriter{}
	tt := ui.NewTester(d.rootView, 1200, 760)
	frameT(d, tt)
	card, ok := tt.Find("终端区域")
	if !ok {
		t.Fatal("terminal area not found")
	}
	if card.X > 0.5 || card.Y > 0.5 || card.W < 1199 || card.H < 700 {
		t.Fatalf("terminal does not fill the window: %+v", card)
	}
	img := tt.Image()
	if img == nil {
		t.Fatal("no terminal frame")
	}
	for _, point := range [][2]int{{0, 0}, {1199, 0}, {0, 700}, {1199, 700}} {
		r, g, b, _ := img.At(point[0], point[1]).RGBA()
		if r>>8 >= 80 && g>>8 >= 80 && b>>8 >= 80 {
			t.Fatalf("light border leaked into terminal at (%d, %d)", point[0], point[1])
		}
	}
}
