package main

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestUIOtherShots(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	saveHost(t, d.app, HostInput{Name: "prod-web-2", Address: "10.0.0.12", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	saveHost(t, d.app, HostInput{Name: "prod-db-1", Address: "10.0.0.21", Port: 22, Username: "root", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "db"})
	d.reloadHosts()
	d.goOverview()
	writeShot(t, "/tmp/ui-overview-new.png", d.view, 1358, 855)
	d.openSettings()
	writeShot(t, "/tmp/ui-settings-new.png", d.view, 1358, 855)
	_ = ui.Context{}
}
