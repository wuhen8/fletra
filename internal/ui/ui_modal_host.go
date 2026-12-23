package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// modalSlot is one form dialog's latest content, declared by a view build.
// The dialog layer itself is a persistent MyGo DialogBase whose open signal
// lives for the life of the window; view rebuilds only refresh the content
// closures the layer draws, so fields keep their focus while the page behind
// the dialog changes.
type modalSlot struct {
	opts         modalOptions
	body, footer func()
}

// alertSlot is the alert variant of the same idea.
type alertSlot struct {
	opts alertOptions
}

// modalOpenPointers is the fixed set of dialog flags the main window can
// show. The order is the paint order: confirmations last, so they stay on
// top of a form that opened them.
func (d *desk) modalOpenPointers() []*bool {
	return []*bool{
		&d.hostModal,
		&d.csvModal,
		&d.credModal,
		&d.commandsModal,
		&d.blockSecretPicker,
		&d.secretModal,
		&d.authModal,
		&d.hostKeyModal,
		&d.prompt.Open,
		&d.pastePrompt.Open,
		&d.confirm.Open,
		&d.quitModal.Open,
	}
}

func (d *desk) ensureModalHost() {
	if d.modalOpens == nil {
		d.modalOpens = make(map[*bool]*ui.Signal[bool])
	}
	if d.modalCloses == nil {
		d.modalCloses = make(map[*bool]func())
	}
	if d.modalWatched == nil {
		d.modalWatched = make(map[*bool]bool)
	}
	if d.modalSlots == nil {
		d.modalSlots = make(map[*bool]*modalSlot)
	}
	if d.alertSlots == nil {
		d.alertSlots = make(map[*bool]*alertSlot)
	}
}

func (d *desk) modalOpenSignal(p *bool) *ui.Signal[bool] {
	d.ensureModalHost()
	sig := d.modalOpens[p]
	if sig == nil {
		sig = ui.NewSignal(*p)
		d.modalOpens[p] = sig
	}
	return sig
}

// renderModalHost declares every dialog once as a native MyGo DialogBase on
// the stable window shell. Opening a dialog only moves its persistent open
// signal, so another dialog opening or the page rebuilding never tears down
// an open layer.
func (d *desk) renderModalHost() {
	d.ensureModalHost()
	for _, p := range d.modalOpenPointers() {
		p := p
		sig := d.modalOpenSignal(p)
		if !d.modalWatched[p] {
			d.modalWatched[p] = true
			// Escape or a backdrop press clears the DialogBase signal only.
			// Mirror that back into the caller's flag and close callback so
			// the next view build does not reopen the dialog.
			ui.Watch(func() bool { return sig.Get() }, func(v, old bool) {
				if v || old == v {
					return
				}
				if *p {
					*p = false
					if cb := d.modalCloses[p]; cb != nil {
						cb()
					}
				}
				delete(d.modalSlots, p)
				delete(d.alertSlots, p)
			})
		}
		ui.DialogBase(sig, func(backdrop, panel ui.Element) {
			d.modalHostLayer(p, sig, backdrop, panel)
		})
	}
}

func (d *desk) modalHostLayer(p *bool, open *ui.Signal[bool], backdrop, panel ui.Element) {
	if slot := d.modalSlots[p]; slot != nil && slot.body != nil {
		modalCardLayer(slot.opts, open, d.scrollState(fmt.Sprintf("modal:%p", p)), func() {
			ui.Dynamic(func() {
				d.buildRegion(func() {
					d.ver.Get()
					d.modalBodyVer.Get()
					if s := d.modalSlots[p]; s != nil && s.body != nil {
						s.body()
					}
				})
			})
		}, func() {
			ui.Dynamic(func() {
				d.buildRegion(func() {
					d.ver.Get()
					if s := d.modalSlots[p]; s != nil && s.footer != nil {
						s.footer()
					}
				})
			})
		}, backdrop, panel)
		return
	}
	if slot := d.alertSlots[p]; slot != nil {
		d.alertCardLayer(slot.opts, open, nil, backdrop, panel)
	}
}

// requestDialogSync asks the window loop to open dialogs whose content was
// just registered by the view build. Signals cannot be written while a
// component body builds, so the check is posted to run after the build.
func (d *desk) requestDialogSync() {
	if d.dialogSyncPosted {
		return
	}
	if c := ui.Current(); c != nil {
		d.dialogSyncPosted = true
		c.Post(func() {
			d.dialogSyncPosted = false
			if d.shuttingDown.Load() {
				return
			}
			d.syncModalOpens()
		})
		return
	}
	if d.rootEl.Valid() {
		d.rootEl.Repaint()
	}
}

// syncModalOpens raises the persistent open signal of every registered
// dialog whose caller flag is set. It runs after the view build refreshed
// the dialog slots, never during the build itself.
func (d *desk) syncModalOpens() {
	for _, p := range d.modalOpenPointers() {
		if !*p {
			continue
		}
		if d.modalSlots[p] == nil && d.alertSlots[p] == nil {
			continue
		}
		if sig := d.modalOpens[p]; sig != nil && !sig.Peek() {
			sig.Set(true)
		}
	}
}
