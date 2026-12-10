package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestUIHostMenuShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	for _, s := range []struct{ name, group string }{{"prod-db", "db"}, {"prod-web-1", "web"}, {"prod-web-2", "web"}, {"bastion", "ops"}} {
		saveHost(t, d.app, HostInput{Name: s.name, Address: "10.0.0.1", Port: 22, Username: "root", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: s.group})
	}
	d.reloadHosts()
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if err := tt.RightClick("prod-web-1"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-host-menu-edit.png", tt)
}
