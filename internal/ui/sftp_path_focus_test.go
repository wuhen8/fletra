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
	d.sidePanel = sidePanelFiles
	d.filesHost = h.ID
	d.filesSession = h.ID
	d.filesLoaded = true
	d.filesLoading = true // keep the panel from starting a real listing
	d.filesDir = "/srv/app"
	d.filesPath = ""
	d.fileAt = -1

	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if err := tt.Click("远程目录"); err != nil {
		t.Fatal(err)
	}
	if !d.textFocus {
		t.Fatal("clicking the remote path did not register text focus")
	}
	// The frame after the click ran the terminal focus keeper. It must not
	// pull the keyboard back before the first keystroke.
	frameT(d, tt)
	for _, ch := range []string{"/", "t", "m", "p"} {
		tt.Type(ch)
		frameT(d, tt)
	}
	if d.filesPath != "/tmp" {
		t.Fatalf("path draft = %q, want /tmp: each rebuild selected the text again", d.filesPath)
	}
}
