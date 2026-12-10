package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestUIGroupShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	for _, s := range []struct{ name, group string }{{"prod-db", "db"}, {"prod-web-1", "web"}, {"prod-web-2", "web"}, {"bastion", "ops"}} {
		saveHost(t, d.app, HostInput{Name: s.name, Address: "10.0.0.1", Port: 22, Username: "root", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: s.group})
	}
	d.reloadHosts()
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if err := tt.RightClick("web"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-groups-new.png", tt)
}

func TestUIGroupPromptShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.promptNewGroup(nil)
	tt := ui.NewTester(d.rootView, 1200, 760)
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-group-prompt.png", tt)
}

func TestUIGroupDarkShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	for _, s := range []struct{ name, group string }{{"prod-web-1", "web"}, {"prod-web-2", "web"}, {"prod-db-1", "db"}} {
		saveHost(t, d.app, HostInput{Name: s.name, Address: "10.0.0.1", Port: 22, Username: "root", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: s.group})
	}
	d.reloadHosts()
	tt := ui.NewTesterWith(d.rootView, 1358, 855, ui.TesterOptions{Dark: true})
	frameT(d, tt)
	if err := tt.RightClick("web"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-groups-dark.png", tt)
}
