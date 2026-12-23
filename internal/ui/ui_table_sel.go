package ui

import "github.com/egoist/mygo/ui"

func (d *desk) hostTableSelection() *ui.Signal[string] {
	if d.hostSel == nil {
		d.hostSel = ui.NewSignal("")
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
	if d.tableSelWatched {
		return
	}
	d.tableSelWatched = true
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
	filePath := ""
	if d.fileAt >= 0 && d.fileAt < len(d.files) {
		filePath = d.files[d.fileAt].Path
	}
	if sig := d.fileTableSelection(); sig.Peek() != filePath {
		sig.Set(filePath)
	}
}

// tableDataHit names the native table under the pointer, if it is showing
// rows there (not the header). Plain row selection is handled by MyGo through
// the table's selection signal, so the input observer skips rebuilding the
// page for it; buttons placed inside a cell mark themselves as actions.
func (d *desk) tableDataHit(x, y float32) string {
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
	if in(d.fileTableEl) {
		return "files"
	}
	if d.screen == screenOverview && in(d.hostTableEl) {
		return "hosts"
	}
	if d.screen == screenSettings && d.settingsNavEl.Valid() {
		r := d.settingsNavEl.Bounds()
		if x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H {
			return "settings"
		}
	}
	return ""
}

// markTableAction tags a button inside a table cell so a click on it still
// rebuilds the view after its own handler runs.
func (d *desk) markTableAction(el ui.Element) ui.Element {
	return el.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
			d.tablePointerAction = true
		}
	})
}
