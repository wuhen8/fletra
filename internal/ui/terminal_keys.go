package ui

import (
	"runtime"

	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/termproto"
)

// termProtoEvent translates a MyGo input event into the framework-neutral
// termproto event. MyGo KeyCode values are USB HID usage IDs, matching
// termproto.Code directly.
func termProtoEvent(ev ui.InputEvent) termproto.Event {
	var out termproto.Event
	switch ev.Kind {
	case ui.InputKeyDown:
		out.Kind = termproto.KindDown
	case ui.InputKeyUp:
		out.Kind = termproto.KindUp
	case ui.InputText:
		out.Kind = termproto.KindText
	default:
		out.Kind = termproto.KindOther
	}
	out.Key = termProtoKey(ev.Key)
	out.Code = termproto.Code(ev.Code)
	out.Repeat = ev.Repeat
	out.Text = ev.Text
	out.Physical = termProtoKey(ev.Physical)
	if ev.Mods&ui.Shift != 0 {
		out.Mods |= termproto.ModShift
	}
	if ev.Mods&ui.Alt != 0 {
		out.Mods |= termproto.ModAlt
	}
	if ev.Mods&ui.Ctrl != 0 {
		out.Mods |= termproto.ModCtrl
	}
	if ev.Mods&ui.Super != 0 {
		out.Mods |= termproto.ModSuper
	}
	return out
}

func termProtoKey(k ui.Key) termproto.Key {
	switch {
	case k >= ui.KeyA && k <= ui.KeyZ:
		return termproto.KeyA + termproto.Key(k-ui.KeyA)
	case k >= ui.Key0 && k <= ui.Key9:
		return termproto.Key0 + termproto.Key(k-ui.Key0)
	case k >= ui.KeyF1 && k <= ui.KeyF12:
		return termproto.KeyF1 + termproto.Key(k-ui.KeyF1)
	}
	switch k {
	case ui.KeyEnter:
		return termproto.KeyEnter
	case ui.KeyEscape:
		return termproto.KeyEscape
	case ui.KeyBackspace:
		return termproto.KeyBackspace
	case ui.KeyTab:
		return termproto.KeyTab
	case ui.KeySpace:
		return termproto.KeySpace
	case ui.KeyDelete:
		return termproto.KeyDelete
	case ui.KeyInsert:
		return termproto.KeyInsert
	case ui.KeyHome:
		return termproto.KeyHome
	case ui.KeyEnd:
		return termproto.KeyEnd
	case ui.KeyPageUp:
		return termproto.KeyPageUp
	case ui.KeyPageDown:
		return termproto.KeyPageDown
	case ui.KeyLeft:
		return termproto.KeyLeft
	case ui.KeyRight:
		return termproto.KeyRight
	case ui.KeyUp:
		return termproto.KeyUp
	case ui.KeyDown:
		return termproto.KeyDown
	case ui.KeyMinus:
		return termproto.KeyMinus
	case ui.KeyEqual:
		return termproto.KeyEqual
	case ui.KeyComma:
		return termproto.KeyComma
	case ui.KeyPeriod:
		return termproto.KeyPeriod
	case ui.KeySlash:
		return termproto.KeySlash
	case ui.KeySemicolon:
		return termproto.KeySemicolon
	case ui.KeyQuote:
		return termproto.KeyQuote
	case ui.KeyBracketLeft:
		return termproto.KeyBracketLeft
	case ui.KeyBracketRight:
		return termproto.KeyBracketRight
	case ui.KeyBackslash:
		return termproto.KeyBackslash
	case ui.KeyBackquote:
		return termproto.KeyBackquote
	case ui.KeyContextMenu:
		return termproto.KeyContextMenu
	}
	return termproto.KeyUnknown
}

// isTermSearchChord keeps the plain Ctrl+F chord out of the terminal's own
// shortcuts. Readline uses Ctrl+F as forward-char and vim uses it as page-down,
// so search opens with Cmd+F on macOS and Ctrl+Shift+F elsewhere, the same
// chords as the common terminal emulators. Ctrl+F itself is left to the shell.
func isTermSearchChord(ev ui.InputEvent) bool {
	if ev.Key != ui.KeyF {
		return false
	}
	if runtime.GOOS == "darwin" {
		return ev.Mods&ui.Super != 0 && ev.Mods&ui.Shift == 0
	}
	return ev.Mods&ui.Ctrl != 0 && ev.Mods&ui.Shift != 0
}

// terminalInputGoesLive reports whether an input event actually goes to the
// shell, and so should return a scrolled-back viewport to the live screen.
// Modifier keys and shortcuts that only read the buffer (copy, select all,
// search) must leave the viewport where it is: jumping to the bottom on Cmd
// alone, or before Cmd+C can copy, loses the lines the user scrolled up to
// read. This matches iTerm2, Terminal.app and MobaXterm.
func terminalInputGoesLive(ev ui.InputEvent) bool {
	if ev.Kind == ui.InputText {
		return ev.Text != ""
	}
	if ev.Kind != ui.InputKeyDown {
		return false
	}
	// A lone modifier, an input-method key or an unmapped key types nothing.
	if ev.Key == ui.KeyUnknown {
		return false
	}
	// Command (Super) shortcuts belong to the app, not the shell. Paste is
	// the one that writes input, so it resumes the live view; copy, select
	// all and search only read the buffer.
	if ev.Mods&ui.Super != 0 {
		return ev.Key == ui.KeyV
	}
	// Ctrl+Shift is the copy/paste family outside macOS. Copy and search
	// leave the viewport alone; paste and ordinary control characters write
	// input and resume live. Ctrl+Shift+Up/Down jumps between prompts.
	if ev.Mods&ui.Ctrl != 0 && ev.Mods&ui.Shift != 0 {
		switch ev.Key {
		case ui.KeyC, ui.KeyF, ui.KeyUp, ui.KeyDown:
			return false
		default:
			return true
		}
	}
	return true
}

// terminalInputCopies reports a shortcut that only reads the buffer on the
// current platform. Ctrl+C is SIGINT normally, but it copies when a selection
// exists (Windows/Linux), and that copy must not discard the scroll position
// before the selection is read.
func terminalInputCopies(ts *termState, ev ui.InputEvent) bool {
	if ev.Kind != ui.InputKeyDown {
		return false
	}
	switch ev.Key {
	case ui.KeyC:
		if ev.Mods&ui.Super != 0 {
			return true
		}
		return ev.Mods&ui.Ctrl != 0 && (ev.Mods&ui.Shift != 0 || (ts != nil && ts.sel.active))
	case ui.KeyA:
		return ev.Mods&ui.Super != 0
	}
	return false
}

// terminalInput translates native key events to the byte sequences an xterm
// expects. Text events carry printable characters; control combinations and
// navigation keys are mapped explicitly.
// termTextClient hands the text an input method commits, and the text the
// user types, to the terminal's input switch, and reports the caret so the
// method's window follows it. It replaces the 0.11 TextCaret/InputMethod pair.
type termTextClient struct {
	d     *desk
	ts    *termState
	input func(ui.InputEvent)
}

func (c termTextClient) InsertText(text string, replace bool, from, to int) {
	if c.ts == nil || c.input == nil || text == "" {
		return
	}
	mods := ui.Modifiers(0)
	if cur := ui.Current(); cur != nil {
		mods = cur.Modifiers()
	}
	c.input(ui.InputEvent{Kind: ui.InputText, Text: text, Mods: mods})
}

// Compose leaves the composition to the platform's own window: the terminal
// takes the text once the input method commits it.
func (c termTextClient) Compose(text string, caret int, replace bool, from, to int) {}

func (c termTextClient) EndComposition() {}

// RefusesComposition keeps the terminal's "disable input method" setting
// effective: MyGo asks before starting a composition and drops it when the
// client refuses.
func (c termTextClient) RefusesComposition() bool {
	return c.d != nil && c.d.settings.TerminalDisableIME
}

func (c termTextClient) TextInputState() ui.TextInputState {
	if c.ts == nil {
		return ui.TextInputState{}
	}
	return ui.TextInputState{Caret: c.ts.inputCaret(), Multiline: true}
}
