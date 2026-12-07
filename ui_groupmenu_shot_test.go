package main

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
	tt := ui.NewTester(d.view, 1358, 855)
	tt.Frame()
	if err := tt.RightClick("web"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	writeTesterShot(t, "/tmp/ui-group-menu-new.png", tt)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.ClickWith(ui.Cmd, "web"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	writeTesterShot(t, "/tmp/ui-group-selected-new.png", tt)
	if err := tt.RightClick("web"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	writeTesterShot(t, "/tmp/ui-group-menu-selected-new.png", tt)
}

func TestUIDarkSelectionShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	a, _ := (&Hosts{app: d.app}).Save(HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	b, _ := (&Hosts{app: d.app}).Save(HostInput{Name: "prod-web-2", Address: "10.0.0.12", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	_, _ = (&Hosts{app: d.app}).Save(HostInput{Name: "prod-db-1", Address: "10.0.0.21", Port: 22, Username: "root", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "db"})
	d.reloadHosts()
	d.selection.Add(a.ID)
	d.selection.Add(b.ID)
	d.goOverview()
	tt := ui.NewTesterWith(d.view, 1358, 855, ui.TesterOptions{Dark: true})
	tt.Frame()
	writeTesterShot(t, "/tmp/ui-selection-dark.png", tt)
}
