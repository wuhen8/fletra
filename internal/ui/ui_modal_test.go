package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestModalLayerDismissalMirrorsCallerFlag: DialogBase can clear its own
// visibility signal without touching the app's open flag, as a press on the
// backdrop does. The frame loop must mirror that back before rebuilding the
// view, or the same dialog is opened again.
func TestModalLayerDismissalMirrorsCallerFlag(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	openFlag := true
	layer := ui.NewSignal(true)
	d.modalSignals = map[*bool]modalBinding{
		&openFlag: {open: layer},
	}
	layer.Set(false)
	d.bumpView()
	if openFlag {
		t.Fatal("a layer closed from outside left the caller's flag set")
	}
	if len(d.modalSignals) != 0 {
		t.Fatal("the closed layer was not released")
	}
}
