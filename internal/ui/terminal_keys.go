package ui

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

func kittyKeyCode(ev ui.InputEvent) int {
	switch ev.Key {
	case ui.KeyEscape:
		return 27
	case ui.KeyEnter:
		return 13
	case ui.KeyTab:
		return 9
	case ui.KeyBackspace:
		return 127
	case ui.KeySpace:
		return 32
	}
	if ev.Key >= ui.KeyA && ev.Key <= ui.KeyZ {
		return int('a' + ev.Key - ui.KeyA)
	}
	if ev.Key >= ui.Key0 && ev.Key <= ui.Key9 {
		return int('0' + ev.Key - ui.Key0)
	}
	switch ev.Key {
	case ui.KeyMinus:
		return '-'
	case ui.KeyEqual:
		return '='
	case ui.KeyComma:
		return ','
	case ui.KeyPeriod:
		return '.'
	case ui.KeySlash:
		return '/'
	case ui.KeySemicolon:
		return ';'
	case ui.KeyQuote:
		return '\''
	case ui.KeyBracketLeft:
		return '['
	case ui.KeyBracketRight:
		return ']'
	case ui.KeyBackslash:
		return '\\'
	case ui.KeyBackquote:
		return '`'
	}
	return 0
}

// kittyKeySequence encodes a key for the Kitty keyboard protocol. Flags:
// 1 disambiguate, 2 report event types, 4 alternate keys, 8 all keys as
// escape codes, 16 associated text. Functional keys keep their legacy CSI
// forms and only gain an explicit modifier/event field; encoding them as
// CSI 57352u makes programs such as Claude Code ignore arrow keys.
func kittyKeySequence(ev ui.InputEvent, flags int, release bool) (string, bool) {
	if flags == 0 {
		return "", false
	}
	if release && flags&2 == 0 {
		return "", false
	}
	mod := 1
	if ev.Mods&ui.Shift != 0 {
		mod++
	}
	if ev.Mods&ui.Alt != 0 {
		mod += 2
	}
	if ev.Mods&ui.Ctrl != 0 {
		mod += 4
	}
	if ev.Mods&ui.Super != 0 {
		mod += 8
	}
	event := 1
	if ev.Repeat {
		event = 2
	}
	if release {
		event = 3
	}
	eventField := ""
	if flags&2 != 0 {
		eventField = ":" + strconv.Itoa(event)
	}

	// Functional keys use CSI 1;mods A/B/C/D/H/F, CSI number;mods ~ and
	// CSI 1;mods P/Q/S. The private-use key codes are constants, not wire
	// encodings.
	switch ev.Key {
	case ui.KeyUp, ui.KeyDown, ui.KeyRight, ui.KeyLeft:
		final := byte('A')
		switch ev.Key {
		case ui.KeyDown:
			final = 'B'
		case ui.KeyRight:
			final = 'C'
		case ui.KeyLeft:
			final = 'D'
		}
		return fmt.Sprintf("\x1b[1;%d%s%c", mod, eventField, final), true
	case ui.KeyHome, ui.KeyEnd:
		final := byte('H')
		if ev.Key == ui.KeyEnd {
			final = 'F'
		}
		return fmt.Sprintf("\x1b[1;%d%s%c", mod, eventField, final), true
	case ui.KeyInsert, ui.KeyDelete, ui.KeyPageUp, ui.KeyPageDown:
		code := 2
		switch ev.Key {
		case ui.KeyDelete:
			code = 3
		case ui.KeyPageUp:
			code = 5
		case ui.KeyPageDown:
			code = 6
		}
		return fmt.Sprintf("\x1b[%d;%d%s~", code, mod, eventField), true
	case ui.KeyF1, ui.KeyF2, ui.KeyF3, ui.KeyF4, ui.KeyF5, ui.KeyF6, ui.KeyF7, ui.KeyF8, ui.KeyF9, ui.KeyF10, ui.KeyF11, ui.KeyF12:
		code, final := 0, byte('~')
		switch ev.Key {
		case ui.KeyF1:
			code, final = 1, 'P'
		case ui.KeyF2:
			code, final = 1, 'Q'
		case ui.KeyF3:
			code = 13
		case ui.KeyF4:
			code, final = 1, 'S'
		case ui.KeyF5:
			code = 15
		case ui.KeyF6:
			code = 17
		case ui.KeyF7:
			code = 18
		case ui.KeyF8:
			code = 19
		case ui.KeyF9:
			code = 20
		case ui.KeyF10:
			code = 21
		case ui.KeyF11:
			code = 23
		case ui.KeyF12:
			code = 24
		}
		return fmt.Sprintf("\x1b[%d;%d%s%c", code, mod, eventField, final), true
	}

	code := kittyKeyCode(ev)
	if code == 0 {
		return "", false
	}
	ambiguous := ev.Key == ui.KeyEscape || mod > 1 || flags&8 != 0 || flags&16 != 0
	if !ambiguous {
		return "", false
	}

	var key strings.Builder
	key.WriteString(strconv.Itoa(code))
	if flags&4 != 0 {
		shifted, base := kittyAlternateKeys(ev, code)
		if shifted != 0 || base != 0 {
			key.WriteByte(':')
			if shifted != 0 {
				key.WriteString(strconv.Itoa(shifted))
			}
			if base != 0 {
				key.WriteByte(':')
				key.WriteString(strconv.Itoa(base))
			}
		}
	}
	fmt.Fprintf(&key, ";%d", mod)
	if flags&2 != 0 {
		fmt.Fprintf(&key, ":%d", event)
	}
	if flags&16 != 0 && !release {
		text := ev.Text
		if text == "" {
			text = string(rune(code))
		}
		if text != "" {
			key.WriteByte(';')
			for i, r := range []rune(text) {
				if i > 0 {
					key.WriteByte(':')
				}
				key.WriteString(strconv.Itoa(int(r)))
			}
		}
	}
	key.WriteByte('u')
	return "\x1b[" + key.String(), true
}

// kittyAlternateKeys returns the shifted and base-layout key codes requested
// by flag 4. A layout we cannot inspect still gets the common US shifted form.
func kittyAlternateKeys(ev ui.InputEvent, code int) (shifted, base int) {
	if ev.Mods&ui.Shift != 0 {
		switch {
		case code >= 'a' && code <= 'z':
			shifted = code - 'a' + 'A'
		case code >= '0' && code <= '9':
			shifted = int(")!@#$%^&*("[code-'0'])
		default:
			if alt, ok := shiftedPunctuation[byte(code)]; ok {
				shifted = int(alt)
			}
		}
	}
	if ev.Physical != 0 && ev.Physical != ev.Key {
		base = kittyKeyCode(ui.InputEvent{Key: ev.Physical})
	}
	return shifted, base
}

var shiftedPunctuation = map[byte]byte{
	'-': '_', '=': '+', '[': '{', ']': '}', '\\': '|',
	';': ':', '\'': '"', ',': '<', '.': '>', '/': '?', '`': '~',
}

// termKeySequence maps a navigation or function key to the sequence an xterm
// expects, honoring DECCKM (application cursor keys) and the xterm modifier
// parameter: 1 + Shift + 2*Alt + 4*Ctrl.
func termKeySequence(ev ui.InputEvent, appCursor bool) string {
	mod := 1
	if ev.Mods&ui.Shift != 0 {
		mod++
	}
	if ev.Mods&ui.Alt != 0 {
		mod += 2
	}
	if ev.Mods&ui.Ctrl != 0 {
		mod += 4
	}
	csi := func(code int, final byte) string {
		if mod > 1 {
			return fmt.Sprintf("\x1b[%d;%d%c", code, mod, final)
		}
		return fmt.Sprintf("\x1b[%d%c", code, final)
	}
	switch ev.Key {
	case ui.KeyEnter:
		if ev.Mods&ui.Alt != 0 {
			return "\x1b\r"
		}
		return "\r"
	case ui.KeyBackspace:
		switch {
		case ev.Mods&ui.Alt != 0:
			return "\x1b\x7f"
		case ev.Mods&ui.Ctrl != 0:
			return "\x08"
		}
		return "\x7f"
	case ui.KeyTab:
		if ev.Mods&ui.Shift != 0 {
			return "\x1b[Z"
		}
		if ev.Mods&ui.Alt != 0 {
			return "\x1b\t"
		}
		return "\t"
	case ui.KeyEscape:
		return "\x1b"
	case ui.KeyUp, ui.KeyDown, ui.KeyRight, ui.KeyLeft:
		final := byte('A')
		switch ev.Key {
		case ui.KeyDown:
			final = 'B'
		case ui.KeyRight:
			final = 'C'
		case ui.KeyLeft:
			final = 'D'
		}
		if mod > 1 {
			return fmt.Sprintf("\x1b[1;%d%c", mod, final)
		}
		if appCursor {
			return "\x1bO" + string(final)
		}
		return "\x1b[" + string(final)
	case ui.KeyHome, ui.KeyEnd:
		final := byte('H')
		if ev.Key == ui.KeyEnd {
			final = 'F'
		}
		if mod > 1 {
			return fmt.Sprintf("\x1b[1;%d%c", mod, final)
		}
		if appCursor {
			return "\x1bO" + string(final)
		}
		return "\x1b[" + string(final)
	case ui.KeyInsert:
		return csi(2, '~')
	case ui.KeyDelete:
		return csi(3, '~')
	case ui.KeyPageUp:
		return csi(5, '~')
	case ui.KeyPageDown:
		return csi(6, '~')
	case ui.KeyF1, ui.KeyF2, ui.KeyF3, ui.KeyF4:
		final := byte('P')
		switch ev.Key {
		case ui.KeyF2:
			final = 'Q'
		case ui.KeyF3:
			final = 'R'
		case ui.KeyF4:
			final = 'S'
		}
		if mod > 1 {
			return fmt.Sprintf("\x1b[1;%d%c", mod, final)
		}
		return "\x1bO" + string(final)
	case ui.KeyF5, ui.KeyF6, ui.KeyF7, ui.KeyF8, ui.KeyF9, ui.KeyF10, ui.KeyF11, ui.KeyF12:
		code := map[ui.Key]int{ui.KeyF5: 15, ui.KeyF6: 17, ui.KeyF7: 18, ui.KeyF8: 19, ui.KeyF9: 20, ui.KeyF10: 21, ui.KeyF11: 23, ui.KeyF12: 24}[ev.Key]
		return csi(code, '~')
	}
	return ""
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

func (c termTextClient) TextInputState() ui.TextInputState {
	if c.ts == nil {
		return ui.TextInputState{}
	}
	return ui.TextInputState{Caret: c.ts.inputCaret(), Multiline: true}
}
