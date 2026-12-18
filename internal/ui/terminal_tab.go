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

// terminalKeyboardFocused reports whether the terminal's canvas holds the
// keyboard. Its keys go to the shell; the view does not follow them.
func (d *desk) terminalKeyboardFocused() bool {
	ts := d.activeTermState()
	return ts != nil && ts.handle.Focused()
}

// terminalOwnsInput reports an input the terminal consumes itself. Its keys,
// including Enter, Tab and Control keys, belong to the shell; rebuilding the
// view under them would take the canvas away, move the keyboard focus and
// drop the key. A modal above the terminal owns the keyboard instead.
func (d *desk) terminalOwnsInput(ev ui.InputEvent) bool {
	if d.modalOpen() || !d.terminalKeyboardFocused() {
		return false
	}
	switch ev.Kind {
	case ui.InputText, ui.InputCompose, ui.InputCommand, ui.InputKeyDown:
		return true
	}
	return false
}

// typingInput reports an input that edits text in a field in place: typed
// text, an input method's composition, an edit command, and the keys that
// move or delete around a caret. A view rebuilt under one of them would take
// the field out from under the user, and none of them changes what the view
// shows.
func typingInput(ev ui.InputEvent) bool {
	switch ev.Kind {
	case ui.InputText, ui.InputCompose, ui.InputCommand:
		return true
	case ui.InputKeyDown:
		if ev.Mods&(ui.Ctrl|ui.Cmd|ui.Alt) != 0 {
			return false
		}
		switch ev.Key {
		case ui.KeyBackspace, ui.KeyDelete, ui.KeyLeft, ui.KeyRight,
			ui.KeyUp, ui.KeyDown, ui.KeyHome, ui.KeyEnd, ui.KeyPageUp, ui.KeyPageDown:
			return true
		}
	}
	return false
}

// modalOpen reports whether a dialog or a prompt above the view is showing.
func (d *desk) modalOpen() bool {
	return d.hostModal || d.credModal || d.csvModal || d.commandsModal ||
		d.secretModal || d.blockSecretPicker || d.authModal || d.hostKeyModal ||
		d.prompt.Open || d.confirm.Open || d.pastePrompt.Open || d.quitModal.Open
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
	if cur := ui.Current(); cur != nil &&
		(cur.FocusTakesText() || cur.FocusSelectsText() || cur.FocusInOverlay()) {
		return
	}
	ts.handle.Focus()
}
