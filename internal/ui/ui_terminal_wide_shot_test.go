package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestUITerminalWideCharacterSelectionShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{
		Name: "prod-web-1", Address: "10.0.0.11", Port: 22,
		Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web",
	})
	d.reloadHosts()
	d.openHost(h.ID)
	ts := d.termFor(h.ID)
	ts.shell = shotTermWriter{}
	ts.emu.Write([]byte("deploy@prod-web-1:~$ echo 中文\r\n中文测试 ABC 123\r\ndeploy@prod-web-1:~$ "))
	d.status[h.ID] = "connected"
	d.settings.AutoCopySelection = false
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if ts.geom.cellW <= 0 || ts.geom.cellH <= 0 {
		t.Fatal("terminal grid not laid out")
	}
	// Start on the zero-width cell after "中"; the selection must snap back
	// to the wide character's first cell instead of dropping it.
	x := ts.geom.offX + ts.geom.cellW*1.5
	y := ts.geom.offY + ts.geom.cellH*1.5
	xx := ts.geom.offX + ts.geom.cellW*12.5
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.MoveTo(ui.Point{X: xx, Y: y})
	tt.Release(ui.Point{X: xx, Y: y})
	if !ts.sel.active || ts.selectionText() != "中文测试 ABC" {
		t.Fatalf("selection = %q active=%v", ts.selectionText(), ts.sel.active)
	}
	writeShot(t, "/tmp/ui-terminal-wide-selection.png", d.view, 1358, 855)
}
