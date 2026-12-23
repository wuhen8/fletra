package ui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

func (d *desk) hostTableSelection() *ui.Signal[string] {
	if d.hostSel == nil {
		key := ""
		if d.overviewAt >= 0 && d.overviewAt < len(d.hosts) {
			key = d.hosts[d.overviewAt].ID
		}
		d.hostSel = ui.NewSignal(key)
	}
	return d.hostSel
}

func (d *desk) fileTableSelection() *ui.Signal[string] {
	if d.fileSel == nil {
		key := ""
		if d.fileAt >= 0 && d.fileAt < len(d.files) {
			key = d.files[d.fileAt].Path
		}
		d.fileSel = ui.NewSignal(key)
	}
	return d.fileSel
}

// installTableSelectionWatches mirrors the native table selection signals into
// the rest of the UI, which still reads the selected row index.
func (d *desk) installTableSelectionWatches() {
	hosts := d.hostTableSelection()
	ui.Watch(func() string { return hosts.Get() }, func(key, _ string) {
		d.overviewAt = -1
		for i := range d.hosts {
			if d.hosts[i].ID == key {
				d.overviewAt = i
				break
			}
		}
	})
	files := d.fileTableSelection()
	ui.Watch(func() string { return files.Get() }, func(path, _ string) {
		d.fileAt = -1
		for i := range d.files {
			if d.files[i].Path == path {
				d.fileAt = i
				break
			}
		}
	})
}

// syncTableSelections pushes programmatic row changes back into the native
// selection signals before a view rebuild.
func (d *desk) syncTableSelections() {
	hostKey := ""
	if d.overviewAt >= 0 && d.overviewAt < len(d.hosts) {
		hostKey = d.hosts[d.overviewAt].ID
	}
	if sig := d.hostTableSelection(); sig.Peek() != hostKey {
		sig.Set(hostKey)
	}
	filePath := ""
	if d.fileAt >= 0 && d.fileAt < len(d.files) {
		filePath = d.files[d.fileAt].Path
	}
	if sig := d.fileTableSelection(); sig.Peek() != filePath {
		sig.Set(filePath)
	}
}

// tableDoubleHit names the native table under the pointer, if it is showing
// rows there (not the header). The window rebuilds after each input, which
// restarts MyGo's click count on the remade row; this lets the root input
// observer recognise the second press of a double click by time and place.
func (d *desk) tableDoubleHit(x, y float32) string {
	for _, p := range d.modalOpenPointers() {
		if *p {
			return ""
		}
	}
	const headerH float32 = 32
	in := func(el ui.Element) bool {
		if !el.Valid() {
			return false
		}
		r := el.Bounds()
		return x >= r.X && x <= r.X+r.W && y >= r.Y+headerH && y <= r.Y+r.H
	}
	if d.screen == screenHost && d.sidePanel == sidePanelFiles && in(d.fileTableEl) {
		return "files"
	}
	if d.screen == screenOverview && in(d.hostTableEl) {
		return "hosts"
	}
	return ""
}

func (d *desk) rowDoublePressed(id string, x, y float32, now time.Time) bool {
	double := id == d.lastRowID && now.Sub(d.lastRowAt) < 450*time.Millisecond &&
		absF32(x-d.lastRowX) < 6 && absF32(y-d.lastRowY) < 6
	d.lastRowID, d.lastRowAt, d.lastRowX, d.lastRowY = id, now, x, y
	return double
}

func absF32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// activateTableRow runs the double-click action for the row the native
// table has chosen, after a remade row lost MyGo's own click count.
func (d *desk) activateTableRow(id string) {
	switch id {
	case "files":
		key := d.fileTableSelection().Peek()
		for _, e := range d.files {
			if e.Path != key {
				continue
			}
			h := hostSummaryOr(d, d.filesHost)
			if e.IsDir {
				d.loadFiles(h.ID, e.Path)
			} else {
				d.openFileEditor(h, e)
			}
			return
		}
	case "hosts":
		key := d.hostTableSelection().Peek()
		for _, h := range d.hosts {
			if h.ID == key {
				d.openHostDoubleClick(h)
				return
			}
		}
	}
}
