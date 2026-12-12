package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A keystroke in the middle of a field must stay where the user put it after
// the rebuild that follows each key. bindStr makes a new signal on every
// build; if the text editor reloads from it, the caret lands at the end and
// the next character is appended there instead of after the one just typed.
func TestSidebarSearchKeepsCaretInTheMiddle(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	saveHost(t, d.app, HostInput{Name: "alpha-host", Address: "10.0.0.1", Port: 22})
	d.reloadHosts()
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if err := tt.Click("搜索主机"); err != nil {
		t.Fatal(err)
	}
	tt.Type("abc")
	frameT(d, tt)
	tt.Key(0, ui.KeyLeft) // before c
	frameT(d, tt)
	tt.Type("X")
	frameT(d, tt)
	tt.Type("Y")
	frameT(d, tt)
	if d.search != "abXYc" {
		t.Fatalf("search = %q, want abXYc: the caret moved to the end on rebuild", d.search)
	}
}
