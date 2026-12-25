package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestHomeReturnsToLastHostTab(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "home-test", Address: "10.0.0.20", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true})
	d.reloadHosts()
	d.openHost(h.ID)
	if d.screen != screenHost || d.current != h.ID {
		t.Fatalf("openHost left screen=%s current=%s", d.screen, d.current)
	}
	d.goOverview()
	if d.screen != screenOverview || d.lastTermTab != "host:"+h.ID {
		t.Fatalf("overview did not remember terminal: screen=%s last=%s", d.screen, d.lastTermTab)
	}
	d.homeAction()
	if d.screen != screenHost || d.current != h.ID {
		t.Fatalf("home did not restore host tab: screen=%s current=%s", d.screen, d.current)
	}
	// The same control returns to the overview when already on that tab.
	d.homeAction()
	if d.screen != screenOverview {
		t.Fatalf("home did not toggle back to overview: %s", d.screen)
	}
}

func TestHomeReturnsToLastLocalTab(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ls := d.addLocalSession()
	d.ensureLocalTab(ls.ID, ls.Title)
	d.screen = screenLocal
	d.termFocus = "local"
	d.currentLocal = ls.ID
	d.lastTermTab = ls.ID
	d.goOverview()
	if d.lastTermTab != ls.ID {
		t.Fatalf("overview lost local tab: %s", d.lastTermTab)
	}
	d.homeAction()
	if d.screen != screenLocal || d.currentLocal != ls.ID {
		t.Fatalf("home did not restore local tab: screen=%s current=%s", d.screen, d.currentLocal)
	}
}

func TestHomeButtonClickRestoresTab(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "home-click", Address: "10.0.0.21", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true})
	d.reloadHosts()
	d.openHost(h.ID)
	d.goOverview()
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	tt.ClickAt(ui.Point{X: 18, Y: 18})
	frameT(d, tt)
	if d.screen != screenHost || d.current != h.ID {
		t.Fatalf("logo click did not restore tab: screen=%s current=%s", d.screen, d.current)
	}
}

func TestHostNavFromOverviewRestoresTab(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "nav-click", Address: "10.0.0.22", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true})
	d.reloadHosts()
	d.openHost(h.ID)
	d.goOverview()
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	tt.ClickAt(ui.Point{X: 20, Y: 58})
	frameT(d, tt)
	if d.screen != screenHost || d.current != h.ID {
		t.Fatalf("host nav did not restore tab: screen=%s current=%s", d.screen, d.current)
	}
}

func TestOverviewTableSelectionAndActionButton(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "action-host", Address: "10.0.0.23", Port: 22})
	d.reloadHosts()
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if _, ok := tt.Find("action-host"); !ok {
		t.Fatal("host row not shown")
	}
	bounds := d.hostTableEl.Bounds()
	pageVer := d.pageVer.Peek()
	tt.ClickCount(ui.Point{X: bounds.X + 60, Y: bounds.Y + 32 + 22}, 1)
	tt.Frame()
	if got := d.pageVer.Peek(); got != pageVer {
		t.Fatalf("selecting a host row rebuilt the page: version %d -> %d", pageVer, got)
	}
	if got := d.hostTableSelection().Peek(); got != h.ID {
		t.Fatalf("host selection = %q, want %q", got, h.ID)
	}
	if err := clickT(d, tt, "删除主机"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !d.confirm.Open {
		t.Fatal("action button in host table did not open the delete confirmation")
	}
}

func TestFTPTableSelectionDoesNotRebuild(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "ftp-select", Protocol: ProtocolFTP, Address: "127.0.0.1", Port: 21})
	d.reloadHosts()
	d.screen = screenHost
	d.current = h.ID
	d.sidePanel = ""
	d.filesHost = h.ID
	d.filesSession = h.ID
	d.filesLoaded = true
	d.filesDir = "/"
	d.filesHome = "/"
	d.files = []FileEntry{{Name: "logs", Path: "/logs", IsDir: true}}
	d.fileAt = -1
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	r, ok := tt.Find("logs")
	if !ok {
		t.Fatal("FTP row not shown")
	}
	pageVer := d.pageVer.Peek()
	tt.ClickCount(r.Center(), 1)
	tt.Frame()
	if got := d.pageVer.Peek(); got != pageVer {
		t.Fatalf("selecting an FTP row rebuilt the page: version %d -> %d", pageVer, got)
	}
	if got := d.fileTableSelection().Peek(); got != "/logs" {
		t.Fatalf("FTP selection = %q, want /logs", got)
	}
}

// TestOverviewHostStatusRefreshKeepsPage guards host connection callbacks:
// status changes refresh the overview cards/table and sidebar through the
// status signal instead of rebuilding the page (and replacing the terminal).
func TestOverviewHostStatusRefreshKeepsPage(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "status-host", Address: "10.0.0.24", Port: 22})
	d.reloadHosts()
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if got := d.connectedCount(); got != 0 {
		t.Fatalf("connected count = %d, want 0", got)
	}
	pageVer := d.pageVer.Peek()
	d.status[h.ID] = "connected"
	d.bumpHostStatus()
	tt.Frame()
	if got := d.pageVer.Peek(); got != pageVer {
		t.Fatalf("host status refresh rebuilt the page: version %d -> %d", pageVer, got)
	}
	if got := d.connectedCount(); got != 1 {
		t.Fatalf("connected count = %d, want 1", got)
	}
	if _, ok := tt.Find("已连接"); !ok {
		t.Fatal("overview host status was not refreshed")
	}
}

// TestBatchStatusUsesHostSignals guards batch connection events: they update
// the run card and host status signals, not the whole view/page versions.
func TestBatchStatusUsesHostSignals(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.ensureViewSignals()
	ver, pageVer, hostVer, navListVer := d.ver.Peek(), d.pageVer.Peek(), d.hostStatusVer.Peek(), d.navListVer.Peek()
	d.updateBatchStatus(func() { d.batchRunning = false })
	if d.ver.Peek() != ver || d.pageVer.Peek() != pageVer {
		t.Fatalf("batch status rebuilt view/page: ver %d->%d page %d->%d", ver, d.ver.Peek(), pageVer, d.pageVer.Peek())
	}
	if d.hostStatusVer.Peek() <= hostVer || d.navListVer.Peek() <= navListVer {
		t.Fatalf("batch status did not refresh host signals: host %d->%d list %d->%d", hostVer, d.hostStatusVer.Peek(), navListVer, d.navListVer.Peek())
	}
}

func TestHostListSignalRefreshesOverviewAndSidebarCounts(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if !tt.HasText("0 台主机") {
		t.Fatalf("initial overview host count missing: %v", tt.Texts())
	}
	pageVer := d.pageVer.Peek()
	saveHost(t, d.app, HostInput{Name: "discovered-agent", Address: "10.0.0.31", Port: 22})
	d.reloadHosts()
	d.bumpHostStatus()
	tt.Frame()
	if got := d.pageVer.Peek(); got != pageVer {
		t.Fatalf("host list signal rebuilt the page: version %d -> %d", pageVer, got)
	}
	for _, want := range []string{"1 台主机", "1 台 · 1 组", "discovered-agent"} {
		if !tt.HasText(want) {
			t.Fatalf("overview/sidebar did not refresh %q: %v", want, tt.Texts())
		}
	}
}
