package ui

import "github.com/egoist/mygo/ui"

func (d *desk) fileTableSelectionFor(v *sftpView) *ui.Signal[string] {
	if v == nil {
		return nil
	}
	if v.fileSel == nil {
		key := ""
		if v.fileAt >= 0 && v.fileAt < len(v.files) {
			key = v.files[v.fileAt].Path
		}
		v.fileSel = ui.NewSignal(key)
	}
	return v.fileSel
}

// installSftpSelectionWatches mirrors each host's native table selection
// signal into its own selected row index. Every SFTP view gets its own watch,
// so selecting a row in one host's window cannot move another host's cursor.
func (d *desk) installSftpSelectionWatches() {
	for _, v := range d.sftpViews {
		if v == nil || v.selectionWatchDone {
			continue
		}
		v.selectionWatchDone = true
		view := v
		sig := d.fileTableSelectionFor(view)
		ui.Watch(func() string {
			return sig.Get()
		}, func(path, _ string) {
			view.fileAt = -1
			for i := range view.files {
				if view.files[i].Path == path {
					view.fileAt = i
					break
				}
			}
		})
	}
}

// syncTableSelections pushes programmatic row changes back into each host's
// native selection signal before a view rebuild.
func (d *desk) syncTableSelections() {
	for _, v := range d.sftpViews {
		if v == nil {
			continue
		}
		filePath := ""
		if v.fileAt >= 0 && v.fileAt < len(v.files) {
			filePath = v.files[v.fileAt].Path
		}
		if sig := d.fileTableSelectionFor(v); sig != nil && sig.Peek() != filePath {
			sig.Set(filePath)
		}
	}
}

// visibleMainFilesView names the file table drawn by the main window, which
// is either a headless SFTP screen or an FTP host's inline file page.
func (d *desk) visibleMainFilesView() *sftpView {
	switch d.screen {
	case screenSFTP:
		return d.sftpViewIf(d.sftpHost)
	case screenHost:
		if h, ok := d.host(d.current); ok && isFTPHost(h) {
			return d.sftpViewIf(h.ID)
		}
	}
	return nil
}

func isFTPHost(h HostSummary) bool {
	return h.Protocol == ProtocolFTP
}

func tableHitAt(el ui.Element, x, y float32) bool {
	if !el.Valid() {
		return false
	}
	const headerH float32 = 32
	r := el.Bounds()
	return x >= r.X && x <= r.X+r.W && y >= r.Y+headerH && y <= r.Y+r.H
}

// tableDataHit names the native table under the pointer in the main window.
func (d *desk) tableDataHit(x, y float32) string {
	for _, p := range d.modalOpenPointers() {
		if *p {
			return ""
		}
	}
	if v := d.visibleMainFilesView(); v != nil && tableHitAt(v.fileTableEl, x, y) {
		return "files"
	}
	if d.screen == screenSettings && d.settingsNavEl.Valid() {
		r := d.settingsNavEl.Bounds()
		if x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H {
			return "settings"
		}
	}
	return ""
}

// sftpTableDataHit is tableDataHit for a per-host SFTP tool window, using
// that window's own table element bounds.
func (d *desk) sftpTableDataHit(v *sftpView, x, y float32) string {
	if v == nil {
		return ""
	}
	for _, p := range d.modalOpenPointers() {
		if *p {
			return ""
		}
	}
	if tableHitAt(v.fileTableEl, x, y) {
		return "files"
	}
	return ""
}
