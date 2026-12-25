package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSFTPPathKeepsFocusAfterClickFrame(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "path-focus", Address: "127.0.0.1", Port: 22})
	d.reloadHosts()
	d.screen = screenHost
	d.current = h.ID
	d.currentSession = h.ID
	v := d.prepareSFTPView(h.ID)
	v.filesLoaded = true
	v.filesLoading = true // keep the window from starting a real listing
	v.filesDir = "/srv/app"
	v.filesPath = ""
	v.fileAt = -1
	d.openSFTPWindow(h)
	d.screen = screenSFTP
	d.sftpHost = h.ID

	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if err := tt.Click("远程目录"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("远程目录") {
		t.Fatal("clicking the remote path did not focus it")
	}
	// The frame after the click ran the terminal focus keeper. It must not
	// pull the keyboard back before the first keystroke.
	frameT(d, tt)
	for _, ch := range []string{"/", "t", "m", "p"} {
		tt.Type(ch)
		frameT(d, tt)
	}
	if v.filesPath != "/tmp" {
		t.Fatalf("path draft = %q, want /tmp: each rebuild selected the text again", v.filesPath)
	}
}
