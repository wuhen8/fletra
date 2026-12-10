package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNewLocalTerminalTakesFocus(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	defer d.closeAllLocalTerminals()

	ls := seedLocalSession(t, d)
	ls.Term.shell = &fakeTermWriter{}
	d.focusLocalSession(ls.ID)

	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	if !d.localSessionRunning(ls) {
		t.Fatalf("local shell did not start: %q", tt.Texts())
	}
	if !tt.Focused("本地终端 sh") {
		t.Fatalf("new local terminal not focused: %q", tt.Texts())
	}
}
