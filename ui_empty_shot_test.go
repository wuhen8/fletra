package main

import "testing"

func TestUIEmptyOverviewShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.reloadHosts()
	d.goOverview()
	writeShot(t, "/tmp/ui-empty-new.png", d.view, 1358, 855)
}
