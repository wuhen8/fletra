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
	d.installTableSelectionWatches()
	d.installSettingsNavWatch()
	applyModernTheme(d.settings.Theme, &d.themeKey)
	d.syncWindowMinimum()
	d.showPendingToast()
	d.appShortcuts()
	root := ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		// Terminal-first shell: no left navigation or page header. Hosts,
		// flows and tasks live in the bottom dock's expandable lists.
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
		d.syncModalSignals()
		d.syncModalOpens()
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
	// The forms refresh their dialog content here, following the view.
	ui.Dynamic(func() {
		d.buildRegion(func() {
			d.ver.Get()
			d.modalDeclVer.Get()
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
	// Every dialog layer is declared once here as a persistent native
	// MyGo DialogBase driven by its own signal. View builds only refresh
	// the content closures the layer draws, so a keystroke in a dialog
	// field or opening another dialog cannot remount the layer and steal
	// focus.
	d.renderModalHost()
}

// declareModals registers the content of every form dialog. The dialog
// host declares the layers from those slots; this function only updates
// what the host would draw.
func (d *desk) declareModals() {
	for _, p := range d.modalOpenPointers() {
		if !*p {
			delete(d.modalSlots, p)
			delete(d.alertSlots, p)
		}
	}
	d.hostModalView()
	d.csvImportView()
	d.secretModalView()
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
