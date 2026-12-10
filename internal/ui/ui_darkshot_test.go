package ui

import (
	"image/png"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

func writeDarkShot(t *testing.T, fn string, v func(), w, h int) {
	t.Helper()
	tt := ui.NewTesterWith(v, float32(w), float32(h), ui.TesterOptions{Dark: true})
	tt.Frame()
	f, err := os.Create(fn)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestUIDarkOverviewShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	saveHost(t, d.app, HostInput{Name: "prod-web-2", Address: "10.0.0.12", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	saveHost(t, d.app, HostInput{Name: "prod-db-1", Address: "10.0.0.21", Port: 22, Username: "root", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "db"})
	d.reloadHosts()
	d.goOverview()
	writeDarkShot(t, "/tmp/ui-overview-dark.png", d.view, 1358, 855)
}
