package ui

import (
	"image/png"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

func writeTesterShot(t *testing.T, fn string, tt *ui.Tester) {
	t.Helper()
	f, err := os.Create(fn)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestUIGroupMenuShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	saveHost(t, d.app, HostInput{Name: "prod-web-2", Address: "10.0.0.12", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	saveHost(t, d.app, HostInput{Name: "prod-db-1", Address: "10.0.0.21", Port: 22, Username: "root", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "db"})
	d.reloadHosts()
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if err := tt.RightClick("web"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-group-menu-new.png", tt)
	tt.Key(0, ui.KeyEscape)
	frameT(d, tt)
	if err := clickWith(d, tt, ui.Cmd, "web"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-group-selected-new.png", tt)
	if err := tt.RightClick("web"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-group-menu-selected-new.png", tt)
}

func TestUIDarkSelectionShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	a, _ := NewHosts(d.app).Save(HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	b, _ := NewHosts(d.app).Save(HostInput{Name: "prod-web-2", Address: "10.0.0.12", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	_, _ = NewHosts(d.app).Save(HostInput{Name: "prod-db-1", Address: "10.0.0.21", Port: 22, Username: "root", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "db"})
	d.reloadHosts()
	d.hostSelection().Add(a.ID)
	d.hostSelection().Add(b.ID)
	d.goOverview()
	tt := ui.NewTesterWith(d.rootView, 1358, 855, ui.TesterOptions{Dark: true})
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-selection-dark.png", tt)
}
