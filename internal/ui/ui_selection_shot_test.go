package ui

import "testing"

func TestUISelectionShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	a, _ := NewHosts(d.app).Save(HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	b, _ := NewHosts(d.app).Save(HostInput{Name: "prod-web-2", Address: "10.0.0.12", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	_, _ = NewHosts(d.app).Save(HostInput{Name: "prod-db-1", Address: "10.0.0.21", Port: 22, Username: "root", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "db"})
	d.reloadHosts()
	d.hostSelection().Add(a.ID)
	d.hostSelection().Add(b.ID)
	d.goOverview()
	writeShot(t, "/tmp/ui-selection-new.png", d.view, 1358, 855)
}
