package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSFTPWindowTitleUsesHostAddress(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	a := saveHost(t, d.app, HostInput{Name: "web-a", Address: "10.0.0.11", Port: 22})
	b := saveHost(t, d.app, HostInput{Name: "web-b", Address: "10.0.0.22", Port: 22})
	d.reloadHosts()

	ka, kb := sftpToolKind(a.ID), sftpToolKind(b.ID)
	if ka == kb || !isSFTPToolKind(ka) || sftpHostIDForKind(ka) != a.ID {
		t.Fatalf("SFTP tool kinds not host-scoped: %q %q", ka, kb)
	}
	if got := toolWindowTitle(d, ka); got != "Fletra SFTP - 10.0.0.11" {
		t.Fatalf("host A title = %q", got)
	}
	if got := toolWindowTitle(d, kb); got != "Fletra SFTP - 10.0.0.22" {
		t.Fatalf("host B title = %q", got)
	}
	if w, h := toolWindowSize(ka, 1360, 880); w != 980 || h != 720 {
		t.Fatalf("SFTP window size = %dx%d, want 980x720", w, h)
	}
}

func TestSFTPDialogScopeIsPerWindow(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	a := saveHost(t, d.app, HostInput{Name: "scope-a", Address: "10.0.0.11", Port: 22})
	b := saveHost(t, d.app, HostInput{Name: "scope-b", Address: "10.0.0.22", Port: 22})
	d.reloadHosts()
	ownerA := sftpToolKind(a.ID)
	d.prompt = promptState{Open: true, Owner: ownerA, Title: "新建文件", Label: "文件名"}

	// The main window has no dialog scope, so a prompt owned by another
	// SFTP window must not appear there.
	d.dialogScope = ""
	if d.modalInScope(d.prompt.Owner) {
		t.Fatal("main window accepted an SFTP-owned prompt")
	}
	// Another host's SFTP window must not show it either.
	d.dialogScope = sftpToolKind(b.ID)
	if d.modalInScope(d.prompt.Owner) {
		t.Fatal("another host's SFTP window accepted the prompt")
	}
	// The owning SFTP window shows it.
	d.dialogScope = ownerA
	if !d.modalInScope(d.prompt.Owner) {
		t.Fatal("owning SFTP window hid its prompt")
	}
	// The prompt renders only inside its owning window scope.
	d.directDialogs = true
	d.ensureViewSignals()
	tt := ui.NewTester(func() {
		d.promptView()
	}, 600, 400)
	tt.Frame()
	if !tt.HasText("新建文件") {
		t.Fatalf("owned prompt missing: %v", tt.Texts())
	}

	// Closing the owning window cancels its pending prompt.
	d.toolWindows = map[string]*toolWindow{ownerA: {Kind: ownerA}}
	d.closeToolWindow(ownerA)
	if d.prompt.Open || d.prompt.Owner != "" {
		t.Fatalf("closed SFTP window kept its prompt: open=%v owner=%q", d.prompt.Open, d.prompt.Owner)
	}
}

func TestLocalTerminalContextMenuViewSwitch(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ls1 := seedLocalSession(t, d)
	ls1.Term.shell = &fakeTermWriter{}
	ls2 := seedLocalSession(t, d)
	ls2.Term.shell = &fakeTermWriter{}
	d.currentLocal = ls2.ID
	d.screen = screenLocal

	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	tt.RightClickAt(ui.Point{X: 700, Y: 200})
	if !tt.HasText("标签视图") || !tt.HasText("平铺视图") {
		t.Fatalf("local terminal menu missing view options: %v", tt.Texts())
	}
	if err := tt.Click("平铺视图"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if d.termViewMode != "tiles" || d.app.Store.Settings().TerminalView != "tiles" || d.screen != screenTerms {
		t.Fatalf("local context menu did not enter tiles: mode=%q stored=%q screen=%q", d.termViewMode, d.app.Store.Settings().TerminalView, d.screen)
	}
	tt.RightClickAt(ui.Point{X: 700, Y: 200})
	if !tt.HasText("同步输入") {
		t.Fatalf("local tiled menu missing sync option: %v", tt.Texts())
	}
	if err := tt.Click("同步输入"); err != nil {
		t.Fatal(err)
	}
	if !d.settings.SyncTerminalInput || !d.app.Store.Settings().SyncTerminalInput {
		t.Fatal("sync input not enabled from local menu")
	}
	tt.RightClickAt(ui.Point{X: 700, Y: 200})
	if !tt.HasText("标签视图") {
		t.Fatalf("local terminal menu missing tab view: %v", tt.Texts())
	}
	if err := tt.Click("标签视图"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if d.termViewMode != "tabs" || d.app.Store.Settings().TerminalView != "tabs" || d.screen != screenLocal {
		t.Fatalf("local context menu did not restore tabs: mode=%q stored=%q screen=%q", d.termViewMode, d.app.Store.Settings().TerminalView, d.screen)
	}
}
