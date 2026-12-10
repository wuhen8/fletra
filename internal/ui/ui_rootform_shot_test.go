package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestUIHostFormBottomShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.openNewHost()
	d.hostForm.Username = "deploy"
	tt := ui.NewTester(d.rootView, 1358, 1200)
	frameT(d, tt)
	writeShotTester(t, "/tmp/ui-host-form-bottom.png", tt)
}
