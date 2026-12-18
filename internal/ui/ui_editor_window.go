package ui

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// showEditorNativeWindow creates or raises the editor's own OS window. The
// editor keeps one native window with a tab per open file, so switching files
// never covers the terminal tabs behind it.
func (d *desk) showEditorNativeWindow() {
	if d.win == nil {
		return // headless tests and the in-app fallback
	}
	w := d.ensureEditorWindow()
	if w.Win != nil && !w.Win.IsDestroyed() {
		d.syncEditorWindowTitle()
		w.Win.Show()
		w.Win.Focus()
		return
	}
	width, height := 980, 660
	x, y := 0, 0
	if d.win != nil {
		cw, ch := d.win.Size()
		if cw > 0 {
			width = int(float32(cw) * 0.68)
		}
		if ch > 0 {
			height = int(float32(ch) * 0.72)
		}
		if width < 720 {
			width = 720
		}
		if width > 1120 {
			width = 1120
		}
		if height < 460 {
			height = 460
		}
		if height > 860 {
			height = 860
		}
		if r := d.win.Bounds(); r.Width > 0 && r.Height > 0 {
			x = r.X + r.Width - width - 28
			y = r.Y + 54
		}
	}
	ver := w.Ver
	if ver == nil {
		ver = ui.NewSignal(0)
		w.Ver = ver
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     editorNativeTitle(w),
		Width:     width,
		Height:    height,
		X:         x,
		Y:         y,
		MinWidth:  520,
		MinHeight: 340,
		StateKey:  "editor",
		Content:   ui.View(func() { auxView(ver, d.editorNativeView) }),
	})
	w.Win = win
	w.Closing = false
	win.OnClose(func(e *mygo.CloseEvent) {
		if w.Closing || e.Quitting || d.shuttingDown.Load() {
			return
		}
		e.PreventDefault()
		d.closeEditorWindow()
	})
	win.OnClosed(func() {
		if w.Win == win {
			w.Win = nil
		}
		w.Closing = false
		// If the platform closed the window without going through our close
		// button, do not leave an invisible editor claiming open tabs.
		if w.Open && w.Win == nil {
			w.Tabs = nil
			w.Active = 0
			w.Open = false
		}
	})
	win.OnFocus(func() {
		// The editor window can be the key window when the app returns from
		// the background; the main window's focus callback does not run then.
		// Only repaint terminal surfaces here: setting FocusPending or
		// rebuilding the auxiliary view would remount the editor underneath
		// the keyboard and swallow the first click or keystroke.
		d.invalidateTerminalView("editor.focus")
	})
	win.Show()
	win.Focus()
	d.syncEditorWindowTitle()
}

func (d *desk) closeEditorNativeWindow() {
	w := d.editor
	if w == nil || w.Win == nil {
		return
	}
	w.Closing = true
	w.Win.Close()
}

func editorNativeTitle(w *editorWindow) string {
	prefix := L("Fletra编辑器")
	if w != nil && w.Active >= 0 && w.Active < len(w.Tabs) {
		if name := w.Tabs[w.Active].Entry.Name; name != "" {
			return prefix + " - " + name
		}
	}
	return prefix
}

func (d *desk) syncEditorWindowTitle() {
	w := d.editor
	if w == nil || w.Win == nil || w.Win.IsDestroyed() {
		return
	}
	w.Win.SetTitle(editorNativeTitle(w))
}
