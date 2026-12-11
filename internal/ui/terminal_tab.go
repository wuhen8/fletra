package ui

import "github.com/egoist/mygo/ui"

// terminalTabFallback keeps Tab doing what a terminal user expects: complete
// the command line, not walk the window's focus ring. The terminal's own
// canvas consumes Tab while it holds the focus; this catches the case where
// the focus sits on a button, a tab or another non-text control, where MyGo
// would otherwise move the focus on every Tab and the shell never sees it.
func (d *desk) terminalTabFallback(k ui.KeyEvent) bool {
	if k.Key != ui.KeyTab || k.Mods&^(ui.Shift|ui.Alt) != 0 {
		return false
	}
	switch d.screen {
	case screenHost, screenLocal, screenTerms:
	default:
		return false
	}
	if d.modalOpen() {
		return false
	}
	// A field taking text owns Tab, as do dialogs: the terminal canvas
	// itself reports true here, but it has already consumed the key.
	if cur := ui.Current(); cur != nil && cur.FocusTakesText() {
		return false
	}
	ts := d.activeTermState()
	if ts == nil || ts.shellWriter() == nil {
		return false
	}
	ev := ui.InputEvent{Kind: ui.InputKeyDown, Key: k.Key, Physical: k.Physical, Code: k.Code, Mods: k.Mods, Repeat: k.Repeat}
	d.terminalInput(ts, ev)
	ev.Kind = ui.InputKeyUp
	d.terminalInput(ts, ev)
	return true
}

// activeTermState is the terminal the current screen is typing into.
func (d *desk) activeTermState() *termState {
	id := d.activeTerminalID()
	if id == "" {
		return nil
	}
	if ls := d.locals[id]; ls != nil {
		return ls.Term
	}
	return d.terms[id]
}

// modalOpen reports whether a dialog or a prompt above the view is showing.
func (d *desk) modalOpen() bool {
	return d.hostModal || d.credModal || d.csvModal || d.commandsModal ||
		d.secretModal || d.blockSecretPicker || d.authModal || d.hostKeyModal ||
		d.prompt.Open || d.confirm.Open || d.pastePrompt.Open || d.quitModal.Open
}

// trackTextFocus remembers that a text field of the terminal screen holds
// the focus, so the frame's focus keeper leaves it alone. MyGo's OnFocus
// setter replaces the previous callback, so any field that also needs its
// own focus handler passes it here instead of calling OnFocus again.
func (d *desk) trackTextFocus(el ui.Element, also ...func(bool)) {
	el.OnFocus(func(on bool) {
		d.textFocus = on
		for _, fn := range also {
			fn(on)
		}
	})
}

// keepTerminalKeyboardFocus gives the keyboard back to the terminal when the
// focus fell to a button, the tab bar or nothing at all. Without it, a click
// that leaves no text field focused makes every Tab walk the window's focus
// ring, in and out of the terminal, instead of completing the command line.
// Text fields and dialogs keep their focus.
func (d *desk) keepTerminalKeyboardFocus() {
	switch d.screen {
	case screenHost, screenLocal, screenTerms:
	default:
		return
	}
	if d.modalOpen() || d.textFocus {
		return
	}
	ts := d.activeTermState()
	if ts == nil || ts.shellWriter() == nil || ts.handle.Focused() {
		return
	}
	if cur := ui.Current(); cur != nil && cur.FocusTakesText() {
		return
	}
	ts.handle.Focus()
}
