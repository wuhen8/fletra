package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (d *desk) view() {
	if d.win == nil {
		d.uiMu.Lock()
		d.uiBuildDepth = 1
		defer func() {
			d.uiBuildDepth = 0
			d.uiMu.Unlock()
		}()
	}
	defer d.recoverCrash("view")
	d.viewContent()
}

// buildRegion runs the body of a dynamic region. A test build has no window
// to marshal background updates onto, so it shares uiMu with runOnUI: the
// frame reads the same state the background write is changing. A real window
// builds on its own UI thread and needs no lock.
func (d *desk) buildRegion(fn func()) {
	if d.win == nil && d.uiBuildDepth == 0 {
		d.uiMu.Lock()
		d.uiBuildDepth = 1
		defer func() {
			d.uiBuildDepth = 0
			d.uiMu.Unlock()
		}()
	}
	fn()
}

func (d *desk) viewContent() {
	d.ensureViewSignals()
	applyModernTheme(d.settings.Theme, &d.themeKey)
	d.syncWindowMinimum()
	d.showPendingToast()
	d.appShortcuts()
	root := ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		ui.Dynamic(func() {
			d.buildRegion(func() {
				d.navVer.Get()
				d.sidebar()
			})
		})
		d.main()
	})
	root.OnKey(d.terminalTabFallback)
	d.rootEl = root
	ui.Overlay(func() {
		ui.Dynamic(func() {
			d.ensureViewSignals()
			d.hostDragVer.Get()
			d.tabDragVer.Get()
			d.hostDragOverlay()
			d.tabDragOverlay()
		})
	})
	// The content of both regions is made by hand: follow the version of
	// each region, and rebuild it from the frame after the input that
	// changed its state is handled. Rebuilding on every frame kept hover
	// and tooltips from ever settling; changes from outside input call
	// d.update/invalidate themselves.
	root.ObserveInput(func(ev ui.InputEvent) { d.afterInput(ev) })
	ui.OnFrame(func(ui.Frame) bool {
		d.showPendingToast()
		if d.focusAfterLayout {
			d.focusAfterLayout = false
		} else {
			d.keepTerminalKeyboardFocus()
		}
		d.syncDialogSlots()
		if d.tipHold {
			return true
		}
		if d.dirty {
			d.dirty = false
			d.bumpView()
		} else {
			d.rootEl.Repaint()
		}
		return true
	})
	// The forms register their dialogs here, following the main area: an
	// opening brings a new slot, and the host declares its layer.
	ui.Dynamic(func() {
		d.buildRegion(func() {
			d.ver.Get()
			d.declareModals()
		})
	})
	// A floating editor panel belongs to the main window's overlay.
	ui.Dynamic(func() {
		d.buildRegion(func() {
			d.ver.Get()
			d.fileEditorView()
		})
	})
	// Form dialogs live in their own layers, declared once per opening by
	// the host below: declaring them again on every build of the view
	// closed and reopened the layer on each keystroke, so a dialog field
	// could take one character before losing the focus. Their content
	// still follows the view through the dynamic inside the frame.
	d.renderModalHost()
}

// declareModals registers the content of every form dialog. The dialog
// host declares the layers from those slots; this function only updates
// what the host would draw.
func (d *desk) declareModals() {
	d.hostModalView()
	d.csvImportView()
	d.credentialModalView()
	d.commandsModalView()
	d.blockSecretPickerView()
	d.authModalView()
	d.hostKeyModalView()
	d.promptView()
	d.confirmView()
	d.pastePromptView()
	d.quitModalView()
}
