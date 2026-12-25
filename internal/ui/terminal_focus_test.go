package ui

import (
	"context"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

type stubTermWriter struct{}

func (stubTermWriter) Write([]byte) error    { return nil }
func (stubTermWriter) Resize(int, int) error { return nil }

func TestTerminalFocusRequestAfterConnect(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{
		Name: "focus-host", Address: "127.0.0.1", Port: 22,
		Username: "deploy", AuthMode: AuthPassword,
	})
	d.reloadHosts()
	d.openHost(h.ID)
	d.bottomPanel = bottomPanelHosts
	ts := d.termFor(h.ID)
	ts.shell = stubTermWriter{}

	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	// Move focus away, as clicking the host list after connecting would.
	if err := clickT(d, tt, "搜索主机"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if tt.Focused("主机终端 " + h.Name) {
		t.Fatal("terminal still had focus before the request")
	}

	ts.wantFocus = true
	frameT(d, tt)
	if !tt.Focused("主机终端 " + h.Name) {
		t.Fatalf("terminal did not take focus after connect: %q", tt.Texts())
	}
}

func TestTerminalFocusFollowsTabSwitch(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h1 := saveHost(t, d.app, HostInput{
		Name: "focus-a", Address: "127.0.0.1", Port: 22,
		Username: "deploy", AuthMode: AuthPassword,
	})
	h2 := saveHost(t, d.app, HostInput{
		Name: "focus-b", Address: "127.0.0.1", Port: 22,
		Username: "deploy", AuthMode: AuthPassword,
	})
	d.reloadHosts()
	d.openHost(h1.ID)
	d.termFor(h1.ID).shell = stubTermWriter{}
	d.openHost(h2.ID)
	d.bottomPanel = bottomPanelHosts
	d.termFor(h2.ID).shell = stubTermWriter{}

	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	// Clicking the sidebar search takes focus away from the terminal. The
	// tab switch should hand it back without a second click on the canvas.
	if err := clickT(d, tt, "搜索主机"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if tt.Focused("主机终端 " + h2.Name) {
		t.Fatal("terminal kept focus after clicking search")
	}

	d.activateTab(workTab{ID: "host:" + h1.ID, Kind: "host", HostID: h1.ID})
	frameT(d, tt)
	if !tt.Focused("主机终端 " + h1.Name) {
		t.Fatalf("tab switch did not focus first terminal: %q", tt.Texts())
	}

	d.activateTab(workTab{ID: "host:" + h2.ID, Kind: "host", HostID: h2.ID})
	frameT(d, tt)
	if !tt.Focused("主机终端 " + h2.Name) {
		t.Fatalf("tab switch did not focus second terminal: %q", tt.Texts())
	}
}

func TestTerminalFocusFollowsSplitTabSwitch(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h1 := saveHost(t, d.app, HostInput{
		Name: "split-a", Address: "127.0.0.1", Port: 22,
		Username: "deploy", AuthMode: AuthPassword,
	})
	h2 := saveHost(t, d.app, HostInput{
		Name: "split-b", Address: "127.0.0.1", Port: 22,
		Username: "deploy", AuthMode: AuthPassword,
	})
	d.reloadHosts()
	d.openHost(h1.ID)
	d.termFor(h1.ID).shell = stubTermWriter{}
	d.openHost(h2.ID)
	d.bottomPanel = bottomPanelHosts
	d.termFor(h2.ID).shell = stubTermWriter{}
	d.openTermsView()

	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	if err := clickT(d, tt, "搜索主机"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)

	d.activateTab(workTab{ID: "host:" + h1.ID, Kind: "host", HostID: h1.ID})
	frameT(d, tt)
	if !tt.Focused("主机终端 " + h1.Name) {
		t.Fatalf("split tab did not focus first terminal: %q", tt.Texts())
	}
}

func TestHostRootLoginRules(t *testing.T) {
	app := newTestApp(t)
	defer app.Close()

	h := saveHost(t, app, HostInput{
		Name: "direct", Address: "127.0.0.1", Port: 22, Username: "root",
		AuthMode: AuthPassword, Password: "pw", PasswordChanged: true,
	})
	if h.Username != "root" {
		t.Fatalf("root summary = %+v", h)
	}

	normal := saveHost(t, app, HostInput{
		Name: "normal", Address: "127.0.0.1", Port: 22, Username: "deploy",
		AuthMode: AuthPassword, Password: "pw", PasswordChanged: true,
	})
	if _, _, err := app.ExecClient(context.Background(), normal.ID, ExecAsRoot); err == nil || !strings.Contains(err.Error(), "root 执行密码") {
		t.Fatalf("missing root password should fail before login, got %v", err)
	}
}

func TestExecTargetPrepare(t *testing.T) {
	direct := &execTarget{}
	cmd, stdin := direct.Prepare("printf hi")
	if cmd != "printf hi" || stdin != nil {
		t.Fatalf("direct = %q %q", cmd, stdin)
	}
	elevated := &execTarget{Elevated: true, RootPassword: "secret"}
	cmd, stdin = elevated.Prepare("printf 'a b'")
	if cmd != "su - root -c 'printf '\"'\"'a b'\"'\"''" {
		t.Fatalf("su command = %q", cmd)
	}
	if string(stdin) != "secret\n" {
		t.Fatalf("stdin = %q", stdin)
	}
}

func TestTerminalFocusRequestIsNotLostAfterShellStarts(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{
		Name: "late-focus", Address: "127.0.0.1", Port: 22,
		Username: "deploy", AuthMode: AuthPassword,
	})
	d.reloadHosts()
	d.openHost(h.ID)
	ts := d.termFor(h.ID)
	ts.wantFocus = true
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	ts.shell = stubTermWriter{}
	frameT(d, tt)
	if !tt.Focused("主机终端 " + h.Name) {
		t.Fatalf("pending focus was lost when the shell became ready: %q", tt.Texts())
	}
}
