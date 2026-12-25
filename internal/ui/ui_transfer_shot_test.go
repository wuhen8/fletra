package ui

import (
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestUITransferQueueShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22})
	d.reloadHosts()
	d.transfers = []*transferTask{
		{ID: 1, Kind: transferUpload, HostID: h.ID, HostName: "prod-web-1", Title: "release.tar.gz", RemoteDir: "/var/www", Status: transferRunning, Total: 48 << 20, Done: 21 << 20, SpeedBPS: 6 << 20, Current: "release.tar.gz"},
		{ID: 2, Kind: transferDownload, HostID: h.ID, HostName: "prod-web-1", Title: "access.log", LocalPath: "/tmp/access.log", Status: transferPaused, Total: 120 << 20, Done: 74 << 20},
		{ID: 3, Kind: transferFolder, HostID: h.ID, HostName: "prod-web-1", Title: "logs", LocalPath: "/tmp/logs.zip", Status: transferFailed, Done: 9 << 20, Err: "读取远程文件失败：connection reset by peer"},
		{ID: 4, Kind: transferUpload, HostID: h.ID, HostName: "prod-web-1", Title: "nginx.conf", RemoteDir: "/etc/nginx", Status: transferDone, Total: 12 << 10, Done: 12 << 10},
	}
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Padding(14), s.Width(360)).Children(func() {
			d.transferQueueView(hostSummaryOr(d, h.ID), false)
		})
	}, 390, 560)
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-transfer-queue.png", tt)
}

func TestUISFTPQueueShot(t *testing.T) {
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
	v.files = []FileEntry{
		{Name: "current", Path: "/home/deploy/releases/current", IsDir: true},
		{Name: "app.jar", Path: "/home/deploy/releases/app.jar", Size: 48 << 20},
		{Name: "deploy.log", Path: "/home/deploy/releases/deploy.log", Size: 12 << 10},
	}
	d.status[h.ID] = "connected"
	d.screen = screenSFTP
	d.sftpHost = h.ID
	d.transfers = []*transferTask{
		{ID: 1, Kind: transferUpload, HostID: h.ID, HostName: "prod-web-1", Title: "release.tar.gz", RemoteDir: "/var/www", Status: transferRunning, Total: 48 << 20, Done: 21 << 20, SpeedBPS: 6 << 20, Current: "release.tar.gz"},
		{ID: 2, Kind: transferDownload, HostID: h.ID, HostName: "prod-web-1", Title: "access.log", LocalPath: "/tmp/access.log", Status: transferPaused, Total: 120 << 20, Done: 74 << 20},
	}
	writeShot(t, "/tmp/ui-sftp-queue.png", d.view, 1358, 855)
}

func TestUIPastePromptShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22})
	d.reloadHosts()
	d.pastePrompt = pastePromptState{
		Open:         true,
		Text:         "cd /var/www/release\nsystemctl stop fletra-demo\ncp release.tar.gz /opt/demo/\nsystemctl start fletra-demo",
		FenceRemoved: true,
		TrailingLine: false,
	}
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-paste-prompt.png", tt)
	if len(tt.Texts()) == 0 {
		t.Fatal("no text rendered")
	}
	for _, line := range tt.Texts() {
		if strings.Contains(line, "粘贴多行文本") {
			return
		}
	}
	t.Fatalf("paste title missing: %+v", tt.Texts())
}
