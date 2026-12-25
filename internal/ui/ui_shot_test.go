package ui

import (
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func writeShot(t *testing.T, fn string, v func(), w, h int) {
	t.Helper()
	tt := ui.NewTester(v, float32(w), float32(h))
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

func writeShotTester(t *testing.T, fn string, tt *ui.Tester) {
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

func TestUISFTPShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.openHost(h.ID)
	v := d.prepareSFTPView(h.ID)
	v.filesLoaded = true
	v.filesDir = "/home/deploy/releases"
	v.filesHome = "/home/deploy"
	v.filesParent = "/home/deploy"
	now := time.Date(2026, 11, 20, 18, 40, 0, 0, time.Local)
	v.files = []FileEntry{{Name: "current", Path: "/home/deploy/releases/current", IsDir: true, ModTime: now.Add(-2 * time.Hour)}, {Name: "app.jar", Path: "/home/deploy/releases/app.jar", Size: 48 << 20, ModTime: now.Add(-3 * time.Hour)}, {Name: "deploy.log", Path: "/home/deploy/releases/deploy.log", Size: 12 << 10, ModTime: now.Add(-8 * time.Minute)}, {Name: "env.example", Path: "/home/deploy/releases/env.example", Size: 3 << 10, ModTime: now.Add(-26 * time.Hour)}, {Name: "rollback.sh", Path: "/home/deploy/releases/rollback.sh", Size: 3 << 10, ModTime: now.Add(-26 * time.Hour)}}
	v.fileAt = 2
	d.status[h.ID] = "connected"
	d.screen = screenSFTP
	d.sftpHost = h.ID
	writeShot(t, "/tmp/ui-sftp-new.png", d.view, 1358, 855)
}
