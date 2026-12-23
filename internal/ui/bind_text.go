package ui

import "github.com/egoist/mygo/ui"

// textBinding is the signal and the last text the field and its string
// agreed on. A field made anew by a rebuild keeps its caret, selection and
// undo history when it edits the same signal with the same text, so each
// string keeps one signal for the life of the desk.
type textBinding struct {
	sig  *ui.Signal[string]
	last string
}

func (d *desk) textBinding(p *string) *textBinding {
	if d.textSignals == nil {
		d.textSignals = make(map[*string]*textBinding)
	}
	if b := d.textSignals[p]; b != nil {
		return b
	}
	b := &textBinding{sig: ui.NewSignal(*p), last: *p}
	d.textSignals[p] = b
	return b
}

// syncTextSignals lines each field's signal and string up before a rebuild.
// A change of the string with the signal where it was is the app setting it:
// a fresh signal makes the new field start from the new text with the caret
// at its end and leaves the old editor untouched, so MyGo declines to carry
// the old caret and history over. A change of the signal with the string
// where it was is the input's own, including undo and redo, which do not run
// OnChange: the string follows the same signal and keeps its history.
func (d *desk) syncTextSignals() {
	// The rebuild that follows remakes the focused text field; MyGo moves
	// the keyboard into its replacement while laying out the next frame.
	// Until then FocusTakesText reports the exiting old element, so the
	// terminal focus keeper waits one frame instead of pulling the keyboard
	// away before the refocus happens.
	d.focusAfterLayout = true
	for p, b := range d.textSignals {
		cur := b.sig.Peek()
		switch {
		case *p == b.last && cur != b.last:
			*p = cur
			b.last = cur
		case cur == b.last && *p != b.last, *p != cur:
			d.textSignals[p] = &textBinding{sig: ui.NewSignal(*p), last: *p}
		case *p == cur:
			b.last = cur
		}
	}
}

// textField is ui.TextInput over p.
func (d *desk) textField(p *string) *ui.TextInputElement {
	b := d.textBinding(p)
	el := ui.TextInput(b.sig)
	el.OnChange(func() {
		v := b.sig.Peek()
		*p = v
		b.last = v
	})
	return el
}

// searchField is MyGo's native SearchField over p: it brings the search
// affordance, Escape-to-clear and the clear button while reusing the same
// stable text signal as textField.
func (d *desk) searchField(p *string) *ui.TextInputElement {
	b := d.textBinding(p)
	el := ui.SearchField(b.sig)
	el.OnChange(func() {
		v := b.sig.Peek()
		*p = v
		b.last = v
	})
	return el
}

// textAreaField is ui.TextArea over p.
func (d *desk) textAreaField(p *string) *ui.TextAreaElement {
	b := d.textBinding(p)
	el := ui.TextArea(b.sig)
	el.OnChange(func() {
		v := b.sig.Peek()
		*p = v
		b.last = v
	})
	return el
}
