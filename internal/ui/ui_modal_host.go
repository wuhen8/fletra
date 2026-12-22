package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// modalSlot is one form dialog declared by a view build. The layer of a
// dialog must be declared once per opening: declaring it again on each
// build of the view closed and reopened it, and a text field inside lost
// the focus after its first character. The frame is declared here, on the
// dialog host outside the view's dynamic, and its content is a dynamic
// that follows the view: the layer stays, the fields keep the focus.
type modalSlot struct {
	open         *ui.Signal[bool]
	opts         modalOptions
	body, footer func()
	seq          int
	// declared is set once the host has picked the slot up. A dialog that
	// opens asks only its own slot to declare its layer, never the layers
	// of the dialogs already on screen.
	declared bool
}

// alertSlot is the alert variant of the same idea. Confirmations used to
// declare their layer inside the view, so every build of the view remade
// the frame; registering here keeps an open confirmation in place while
// the page behind it changes.
type alertSlot struct {
	open     *ui.Signal[bool]
	opts     alertOptions
	seq      int
	declared bool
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

func (d *desk) ensureDialogSignals() {
	if d.modalVers == nil {
		d.modalVers = make(map[*bool]*ui.Signal[int], len(d.modalOpenPointers()))
	}
	for _, p := range d.modalOpenPointers() {
		if d.modalVers[p] == nil {
			d.modalVers[p] = ui.NewSignal(0)
		}
	}
}

func (d *desk) modalVer(p *bool) *ui.Signal[int] {
	d.ensureDialogSignals()
	return d.modalVers[p]
}

func (d *desk) bumpModal(p *bool) {
	d.modalVer(p).Set(d.modalVer(p).Get() + 1)
}

// renderModalHost declares one fixed dynamic per dialog flag. A dialog's
// layer is built when its own version moves, so opening a second dialog
// does not tear down the first one and drop the focus in its fields.
func (d *desk) renderModalHost() {
	d.ensureDialogSignals()
	for _, p := range d.modalOpenPointers() {
		p := p
		ui.Dynamic(func() {
			d.buildRegion(func() {
				d.modalVer(p).Get()
				if slot, ok := d.modalSlots[p]; ok && slot.open.Get() && slot.body != nil {
					slot := slot
					modalCardFrame(slot.opts, slot.open, d.scrollState(fmt.Sprintf("modal:%p", slot.opts.Open)), func() {
						ui.Dynamic(func() {
							d.buildRegion(func() {
								d.ver.Get()
								d.modalBodyVer.Get()
								slot.body()
							})
						})
					}, func() {
						ui.Dynamic(func() {
							d.buildRegion(func() {
								d.ver.Get()
								if slot.footer != nil {
									slot.footer()
								}
							})
						})
					})
					return
				}
				if slot, ok := d.alertSlots[p]; ok && slot.open.Get() {
					d.alertCardFrame(slot.opts, slot.open, false)
				}
			})
		})
	}
}

// requestDialogSync asks the host to pick up a slot that the view build just
// registered. Signals cannot be written while a component body builds, so the
// check is posted to the window loop: it runs after the build and requests the
// frame that shows the dialog, instead of leaving the click with no visible
// result until some later input happens to produce one.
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
			d.syncDialogSlots()
		})
		return
	}
	if d.rootEl.Valid() {
		d.rootEl.Repaint()
	}
}

// syncDialogSlots asks the host to declare the dialogs whose slot is new
// since the last frame. A dialog that opens is declared on the frame after
// the view build that registered it; its own version moves, not the whole
// host's.
func (d *desk) syncDialogSlots() {
	for _, p := range d.modalOpenPointers() {
		if slot := d.modalSlots[p]; slot != nil {
			if slot.open.Get() && !slot.declared {
				slot.declared = true
				d.bumpModal(p)
			} else if !slot.open.Get() {
				slot.declared = false
			}
		}
		if slot := d.alertSlots[p]; slot != nil {
			if slot.open.Get() && !slot.declared {
				slot.declared = true
				d.bumpModal(p)
			} else if !slot.open.Get() {
				slot.declared = false
			}
		}
	}
}
