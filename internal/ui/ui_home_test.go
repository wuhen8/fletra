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
