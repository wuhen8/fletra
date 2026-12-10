package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A long line that wraps at the narrower window must be rebuilt at the wider
// width instead of being truncated at the old boundary.
func TestTerminalReflowOnWidthChange(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{
		Name: "reflow", Address: "10.0.0.12", Port: 22,
		Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true,
	})
	d.reloadHosts()
	d.openHost(h.ID)
	ts := d.termFor(h.ID)
	ts.shell = shotTermWriter{}
	long := strings.Repeat("0123456789", 12)
	ts.emu.Write([]byte(long + "\r\n"))
	d.status[h.ID] = "connected"

	tt := ui.NewTester(d.rootView, 720, 560)
	frameT(d, tt)
	narrow := ts.geom.cols
	if narrow >= len(long) {
		t.Fatalf("terminal too wide for the test: %d cols", narrow)
	}
	if got := ts.fullText(); got != long {
		t.Fatalf("text before resize = %q", got)
	}

	tt.Resize(1180, 700)
	frameT(d, tt)
	if ts.geom.cols <= narrow {
		t.Fatalf("terminal did not widen: %d -> %d", narrow, ts.geom.cols)
	}
	if got := ts.fullText(); got != long {
		t.Fatalf("text after resize = %q", got)
	}
}
