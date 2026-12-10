package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTerminalFocusAfterTabClick(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h1 := saveHost(t, d.app, HostInput{Name: "tab-a", Address: "127.0.0.1", Port: 22, Username: "deploy", AuthMode: AuthPassword})
	h2 := saveHost(t, d.app, HostInput{Name: "tab-b", Address: "127.0.0.1", Port: 22, Username: "deploy", AuthMode: AuthPassword})
	d.reloadHosts()
	d.openHost(h1.ID)
	d.termFor(h1.ID).shell = stubTermWriter{}
	d.openHost(h2.ID)
	d.termFor(h2.ID).shell = stubTermWriter{}
	// Keep the host list collapsed so the tab named tab-a is the only
	// clickable tab-a label; the sidebar row would now only select, not open.
	d.leftCollapsed = true
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	if err := clickT(d, tt, "展开命令输入"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if err := clickT(d, tt, "tab-a"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !tt.Focused("主机终端 tab-a") {
		t.Fatalf("clicking tab-a did not focus terminal: %q", tt.Texts())
	}
}
