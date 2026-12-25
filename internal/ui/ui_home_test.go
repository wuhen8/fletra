package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestGoHomeRestoresLastTerminalTab(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "home-test", Address: "10.0.0.20", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true})
	d.reloadHosts()
	d.openHost(h.ID)
	if d.screen != screenHost || d.current != h.ID {
		t.Fatalf("openHost left screen=%s current=%s", d.screen, d.current)
	}
	d.goHome()
	if d.screen != screenHost || d.current != h.ID || d.lastTermTab != "host:"+h.ID {
		t.Fatalf("goHome did not keep/restore host terminal: screen=%s current=%s last=%s", d.screen, d.current, d.lastTermTab)
	}
}

func TestGoHomeWithNoTabLandsOnEmptyLocalTerminal(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.bottomPanel = ""
	d.goHome()
	if d.screen != screenLocal {
		t.Fatalf("goHome without tabs = %s, want local terminal", d.screen)
	}
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	if !tt.HasText("打开本地终端") {
		t.Fatalf("empty local terminal state missing: %v", tt.Texts())
	}
	if !tt.HasText("主机") || !tt.HasText("编排") || !tt.HasText("任务") || !tt.HasText("设置") {
		t.Fatalf("bottom dock entries missing: %v", tt.Texts())
	}
}

func TestSingleTabHidesTabBarAndSecondTabShowsIt(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.bottomPanel = ""
	ls := d.addLocalSession()
	d.ensureLocalTab(ls.ID, ls.Title)
	d.screen = screenLocal
	d.currentLocal = ls.ID
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	if tt.HasText("关闭标签") {
		t.Fatalf("single tab should not show the tab strip: %v", tt.Texts())
	}
	second := d.addLocalSession()
	d.ensureLocalTab(second.ID, second.Title)
	frameT(d, tt)
	if _, ok := tt.Find("关闭标签"); !ok {
		t.Fatalf("second tab should reveal the tab strip: %v", tt.Texts())
	}
}

func TestBottomHostsListRefreshesWithoutPageRebuild(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.bottomPanel = bottomPanelHosts
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if !tt.HasText("0 台") {
		t.Fatalf("initial host count missing: %v", tt.Texts())
	}
	pageVer := d.pageVer.Peek()
	saveHost(t, d.app, HostInput{Name: "discovered-agent", Address: "10.0.0.31", Port: 22})
	d.reloadHosts()
	d.bumpHostStatus()
	tt.Frame()
	if got := d.pageVer.Peek(); got != pageVer {
		t.Fatalf("host list signal rebuilt the page: version %d -> %d", pageVer, got)
	}
	for _, want := range []string{"1 台", "discovered-agent"} {
		if !tt.HasText(want) {
			t.Fatalf("bottom host list did not refresh %q: %v", want, tt.Texts())
		}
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
