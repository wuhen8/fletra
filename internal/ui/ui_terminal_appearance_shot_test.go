package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestUITerminalAppearanceShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.openSettings()
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if !tt.HasText("终端外观") {
		t.Fatal("terminal appearance card missing")
	}
	writeShot(t, "/tmp/ui-terminal-appearance.png", d.view, 1358, 855)
}
