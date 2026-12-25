package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

type shotTermWriter struct{}

func (shotTermWriter) Write([]byte) error    { return nil }
func (shotTermWriter) Resize(int, int) error { return nil }

func TestUIHostShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.openHost(h.ID)
	ts := d.termFor(h.ID)
	ts.shell = shotTermWriter{}
	ts.emu.Write([]byte("deploy@prod-web-1:~$ "))
	d.status[h.ID] = "connected"
	writeShot(t, "/tmp/ui-host-new.png", d.view, 1358, 855)
}

func TestUIHostDockTooltipShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.openHost(h.ID)
	ts := d.termFor(h.ID)
	ts.shell = shotTermWriter{}
	ts.emu.Write([]byte("deploy@prod-web-1:~$ "))
	d.status[h.ID] = "connected"
	showTabBarForTest(d, "host:"+h.ID)
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	r, ok := tt.Find("展开命令输入")
	if !ok {
		t.Fatal("command dock button not found")
	}
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	frameT(d, tt)
	tt.Advance(700 * time.Millisecond)
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-host-dock-tooltip.png", tt)
}

func TestUIHostCompactShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.openHost(h.ID)
	writeShot(t, "/tmp/ui-host-1200-compact.png", d.view, 1200, 760)
}

func TestUIHostConnectedCompactShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.openHost(h.ID)
	ts := d.termFor(h.ID)
	ts.shell = shotTermWriter{}
	ts.emu.Write([]byte("deploy@prod-web-1:~$ "))
	d.status[h.ID] = "connected"
	writeShot(t, "/tmp/ui-host-connected-1200.png", d.view, 1200, 760)
}

func TestUIHostCommandSenderShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.openHost(h.ID)
	ts := d.termFor(h.ID)
	ts.shell = shotTermWriter{}
	ts.emu.Write([]byte("deploy@prod-web-1:~$ "))
	d.status[h.ID] = "connected"
	d.bottomPanel = bottomPanelCommands
	writeShot(t, "/tmp/ui-host-sender.png", d.view, 1358, 855)
}

func TestUIHostBlocksShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.openHost(h.ID)
	ts := d.termFor(h.ID)
	ts.shell = shotTermWriter{}
	ts.emu.Write([]byte("deploy@prod-web-1:~$ "))
	d.status[h.ID] = "connected"
	d.settings.CommandBlocks = []CommandBlock{
		{ID: "cmd_disk", Name: "查看磁盘", Command: "df -h"},
		{ID: "cmd_jump", Name: "登录跳板机", Command: "ssh root@10.0.0.12\n{{@enter}}\n{{@expect \"Password:\" 10s}}\n{{secret.ROOT_PASSWORD}}\n{{@enter}}"},
		{ID: "cmd_logs", Name: "跟踪日志", Command: "tail -f /var/log/syslog"},
	}
	d.bottomPanel = bottomPanelBlocks
	writeShot(t, "/tmp/ui-host-blocks.png", d.view, 1358, 855)
}

func TestUIHostTerminalMenuShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.openHost(h.ID)
	ts := d.termFor(h.ID)
	ts.shell = shotTermWriter{}
	ts.emu.Write([]byte("deploy@prod-web-1:~$ "))
	d.status[h.ID] = "connected"
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	tt.RightClickAt(ui.Point{X: 700, Y: 300})
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-host-terminal-menu.png", tt)
}

func TestUITabCloseConfirmShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.openHost(h.ID)
	ts := d.termFor(h.ID)
	ts.shell = shotTermWriter{}
	ts.emu.Write([]byte("deploy@prod-web-1:~$ "))
	d.status[h.ID] = "connected"
	showTabBarForTest(d, "host:"+h.ID)
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if err := clickT(d, tt, "关闭标签"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-tab-close-confirm.png", tt)
}

func TestUITabCloseConfirmDarkShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.openHost(h.ID)
	ts := d.termFor(h.ID)
	ts.shell = shotTermWriter{}
	ts.emu.Write([]byte("deploy@prod-web-1:~$ "))
	d.status[h.ID] = "connected"
	showTabBarForTest(d, "host:"+h.ID)
	tt := ui.NewTesterWith(d.rootView, 1358, 855, ui.TesterOptions{Dark: true})
	frameT(d, tt)
	if err := clickT(d, tt, "关闭标签"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-tab-close-confirm-dark.png", tt)
}

func TestUITabContextMenuShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	for _, h := range []HostInput{
		{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"},
		{Name: "prod-web-2", Address: "10.0.0.12", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"},
		{Name: "prod-db-1", Address: "10.0.0.21", Port: 22, Username: "root", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "db"},
	} {
		saveHost(t, d.app, h)
	}
	d.reloadHosts()
	for _, h := range d.hosts {
		d.openHost(h.ID)
		d.status[h.ID] = ""
		if ts := d.terms[h.ID]; ts != nil {
			ts.connecting.Store(false)
		}
	}
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	tt.RightClickAt(ui.Point{X: 500, Y: 12})
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-tab-context-menu.png", tt)
}

func TestUIFTPHostShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{
		Name: "ftp-mirror", Protocol: ProtocolFTP, Address: "ftp.example.com", Port: 21,
		Username: "deploy", AuthMode: AuthAuto, Password: "x", PasswordChanged: true, Group: "web",
	})
	d.reloadHosts()
	d.openHost(h.ID)
	v := d.prepareSFTPView(h.ID)
	v.filesLoaded = true
	v.filesDir = "/home/deploy"
	v.filesHome = "/home/deploy"
	v.filesParent = "/"
	now := time.Date(2026, 11, 22, 14, 30, 0, 0, time.Local)
	v.files = []FileEntry{
		{Name: "releases", Path: "/home/deploy/releases", IsDir: true, ModTime: now.Add(-2 * time.Hour)},
		{Name: "shared", Path: "/home/deploy/shared", IsDir: true, ModTime: now.Add(-30 * time.Hour)},
		{Name: "app.jar", Path: "/home/deploy/app.jar", Size: 48 << 20, ModTime: now.Add(-3 * time.Hour)},
		{Name: "deploy.log", Path: "/home/deploy/deploy.log", Size: 12 << 10, ModTime: now.Add(-8 * time.Minute)},
		{Name: "env.example", Path: "/home/deploy/env.example", Size: 3 << 10, ModTime: now.Add(-26 * time.Hour)},
		{Name: "rollback.sh", Path: "/home/deploy/rollback.sh", Size: 3 << 10, ModTime: now.Add(-26 * time.Hour)},
	}
	v.fileAt = 3
	writeShot(t, "/tmp/ui-ftp-host.png", d.view, 1358, 855)
	writeShot(t, "/tmp/ui-ftp-host-1200.png", d.view, 1200, 760)
}
