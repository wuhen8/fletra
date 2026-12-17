package ui

import "github.com/egoist/mygo/ui"

// A structural rebuild makes every text field anew, and a field starts with
// its caret at the end. Typing no longer rebuilds the view, but clicks,
// dialogs and background changes still do; without help a character typed
// in the middle of a field would jump the caret to the end after one of
// those and the next one land there. These helpers register each field with
// its string, remember the caret and the selection of the focused one before
// a rebuild, and put them back into the field of the next build.
type deskTextField struct {
	ptr *string
	sel func() (int, int)
	set func(start, end int)
}

type deskCaret struct {
	ptr        *string
	start, end int
	text       string
}

// textField is ui.TextInput over p, registered so its caret survives a
// structural rebuild.
func (d *desk) textField(p *string) *ui.TextInputElement {
	el := ui.TextInput(bindStr(p))
	d.bindTextField(p, el.Element, el.TextSelection, func(start, end int) {
		el.SetTextSelection(start, end)
	})
	return el
}

// textAreaField is ui.TextArea over p, with the same caret care.
func (d *desk) textAreaField(p *string) *ui.TextAreaElement {
	el := ui.TextArea(bindStr(p))
	d.bindTextField(p, el.Element, el.TextSelection, func(start, end int) {
		el.SetTextSelection(start, end)
	})
	return el
}

func (d *desk) bindTextField(p *string, el ui.Element, sel func() (int, int), set func(start, end int)) {
	if d.textFields == nil {
		d.textFields = make(map[*string]*deskTextField)
	}
	ref := &deskTextField{ptr: p, sel: sel, set: set}
	d.textFields[p] = ref
	el.OnFocus(func(on bool) {
		if on {
			d.lastTextField = ref
		} else if d.lastTextField == ref {
			d.lastTextField = nil
		}
		// A focus may move straight from one field to the next: the new
		// field's callback can run before the old field's, so clearing on
		// every blur would say no field is focused while one is.
		d.textFocus = d.lastTextField != nil
	})
	// The app may have changed the text since the caret was saved; only
	// put it back into the same text it was of.
	if c := d.caretPending; c != nil && c.ptr == p && *p == c.text {
		set(c.start, c.end)
		d.caretPending = nil
	}
}

// captureTextCaret remembers where the focused field's caret and selection
// are, before the view is built again.
func (d *desk) captureTextCaret() {
	ref := d.lastTextField
	if ref == nil {
		d.caretPending = nil
		return
	}
	start, end := ref.sel()
	d.caretPending = &deskCaret{ptr: ref.ptr, start: start, end: end, text: *ref.ptr}
}
