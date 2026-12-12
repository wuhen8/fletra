package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestToastAppearsAfterUpdate(t *testing.T) {
	d := newTestDesk(t)
	tt := ui.NewTester(d.rootView, 900, 600)
	d.update(func() { d.toast("toast-regression-marker") })
	tt.Frame()
	if !tt.HasText("toast-regression-marker") {
		t.Fatalf("toast missing after update: %q", tt.Texts())
	}
}
