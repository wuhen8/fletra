package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSFTPWindowStates(t *testing.T) {
	cases := []struct {
		name string
		prep func(v *sftpView)
		w, h int
	}{
		{"empty", func(v *sftpView) { v.filesLoaded = true }, 1200, 820},
		{"loaded", func(v *sftpView) {
			v.filesLoaded = true
			v.files = []FileEntry{{Name: "a", Path: "/root/a"}, {Name: "dir", Path: "/root/dir", IsDir: true}}
		}, 1200, 820},
		{"loading", func(v *sftpView) { v.filesLoading = true }, 1200, 820},
		{"error", func(v *sftpView) { v.filesLoaded = true; v.filesErr = "boom" }, 1200, 820},
		{"bad-row", func(v *sftpView) { v.filesLoaded = true; v.fileAt = 9 }, 1200, 820},
		{"narrow", func(v *sftpView) { v.filesLoaded = true; v.files = []FileEntry{{Name: "a", Path: "/a"}} }, 608, 300},
		{"wide", func(v *sftpView) { v.filesLoaded = true }, 1800, 1000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newTestDesk(t)
			defer d.app.Close()
			h, err := NewHosts(d.app).Save(HostInput{Name: tc.name, Address: "127.0.0.1", Port: 22, Username: "root", AuthMode: AuthAuto})
			if err != nil {
				t.Fatal(err)
			}
			d.reloadHosts()
			d.openHost(h.ID)
			v := d.prepareSFTPView(h.ID)
			tc.prep(v)
			d.screen = screenSFTP
			d.sftpHost = h.ID
			tt := ui.NewTester(d.rootView, float32(tc.w), float32(tc.h))
			frameT(d, tt)
			if !tt.HasText("SFTP") {
				t.Fatalf("SFTP window header missing at %dx%d: %v", tc.w, tc.h, tt.Texts())
			}
			tt.Advance(10 * time.Millisecond)
		})
	}
}

func TestDropSFTPViewClosesWindowAndDropsInFlightListing(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "drop-view", Address: "127.0.0.1", Port: 22})
	d.reloadHosts()
	d.openHost(h.ID)
	v := d.prepareSFTPView(h.ID)
	v.filesLoading = true
	v.filesDir = "/srv/keep"
	d.screen = screenSFTP
	d.sftpHost = h.ID
	d.openSFTPWindow(h)

	d.dropSFTPView(h.ID)
	if d.sftpViewIf(h.ID) != nil {
		t.Fatal("dropSFTPView kept the host's state")
	}
	if d.sftpWindowOpen(h.ID) {
		t.Fatal("dropSFTPView kept the host's window open")
	}
	if d.screen != screenLocal || d.sftpHost != "" {
		t.Fatalf("screen=%q sftpHost=%q, want fallback to local", d.screen, d.sftpHost)
	}
}
