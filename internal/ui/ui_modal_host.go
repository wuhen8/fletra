package ui

import (
	"fmt"
	"sort"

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
}

// renderModals declares the layers of the form dialogs that are open.
func (d *desk) renderModals() {
	if len(d.modalSlots) == 0 {
		return
	}
	slots := make([]*modalSlot, 0, len(d.modalSlots))
	for _, slot := range d.modalSlots {
		if slot.open.Get() && slot.body != nil {
			slots = append(slots, slot)
		}
	}
	sort.Slice(slots, func(i, j int) bool { return slots[i].seq < slots[j].seq })
	for _, slot := range slots {
		slot := slot
		modalCardFrame(slot.opts, slot.open, func() {
			ui.Dynamic(func() {
				d.ver.Get()
				slot.body()
			})
		}, func() {
			ui.Dynamic(func() {
				d.ver.Get()
				if slot.footer != nil {
					slot.footer()
				}
			})
		})
	}
}

// syncDialogSlots asks the host to declare the dialogs whose open set
// changed since the last frame. A dialog that opens is declared on the
// frame after the view build that registered it.
func (d *desk) syncDialogSlots() {
	if len(d.modalSlots) == 0 {
		if d.dialogKey != "" {
			d.dialogKey = ""
			d.bumpDialogs()
		}
		return
	}
	slots := make([]*modalSlot, 0, len(d.modalSlots))
	for _, slot := range d.modalSlots {
		slots = append(slots, slot)
	}
	sort.Slice(slots, func(i, j int) bool { return slots[i].seq < slots[j].seq })
	key := ""
	for _, slot := range slots {
		key += fmt.Sprintf("%d:%t;", slot.seq, slot.open.Get())
	}
	if key == d.dialogKey {
		return
	}
	d.dialogKey = key
	d.bumpDialogs()
}

func (d *desk) bumpDialogs() {
	if d.dialogVer == nil {
		return
	}
	d.dialogVer.Set(d.dialogVer.Get() + 1)
}
