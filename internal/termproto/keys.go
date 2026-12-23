package termproto

import (
	"fmt"
	"strconv"
	"strings"
)

func KittyKeyCode(ev Event) int {
	switch ev.Key {
	case KeyEscape:
		return 27
	case KeyEnter:
		return 13
	case KeyTab:
		return 9
	case KeyBackspace:
		return 127
	case KeySpace:
		return 32
	}
	if ev.Key >= KeyA && ev.Key <= KeyZ {
		return int('a' + ev.Key - KeyA)
	}
	if ev.Key >= Key0 && ev.Key <= Key9 {
		return int('0' + ev.Key - Key0)
	}
	switch ev.Key {
	case KeyMinus:
		return '-'
	case KeyEqual:
		return '='
	case KeyComma:
		return ','
	case KeyPeriod:
		return '.'
	case KeySlash:
		return '/'
	case KeySemicolon:
		return ';'
	case KeyQuote:
		return '\''
	case KeyBracketLeft:
		return '['
	case KeyBracketRight:
		return ']'
	case KeyBackslash:
		return '\\'
	case KeyBackquote:
		return '`'
	}
	return 0
}

// KittyKeySequence encodes a key for the Kitty keyboard protocol. Flags:
// 1 disambiguate, 2 report event types, 4 alternate keys, 8 all keys as
// escape codes, 16 associated text. Functional keys keep their legacy CSI
// forms and only gain an explicit modifier/event field; encoding them as
// CSI 57352u makes programs such as Claude Code ignore arrow keys.
func KittyKeySequence(ev Event, flags int, release bool) (string, bool) {
	if flags == 0 {
		return "", false
	}
	if release && flags&2 == 0 {
		return "", false
	}
	mod := 1
	if ev.Mods&ModShift != 0 {
		mod++
	}
	if ev.Mods&ModAlt != 0 {
		mod += 2
	}
	if ev.Mods&ModCtrl != 0 {
		mod += 4
	}
	if ev.Mods&ModSuper != 0 {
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
	case KeyUp, KeyDown, KeyRight, KeyLeft:
		final := byte('A')
		switch ev.Key {
		case KeyDown:
			final = 'B'
		case KeyRight:
			final = 'C'
		case KeyLeft:
			final = 'D'
		}
		return fmt.Sprintf("\x1b[1;%d%s%c", mod, eventField, final), true
	case KeyHome, KeyEnd:
		final := byte('H')
		if ev.Key == KeyEnd {
			final = 'F'
		}
		return fmt.Sprintf("\x1b[1;%d%s%c", mod, eventField, final), true
	case KeyInsert, KeyDelete, KeyPageUp, KeyPageDown:
		code := 2
		switch ev.Key {
		case KeyDelete:
			code = 3
		case KeyPageUp:
			code = 5
		case KeyPageDown:
			code = 6
		}
		return fmt.Sprintf("\x1b[%d;%d%s~", code, mod, eventField), true
	case KeyF1, KeyF2, KeyF3, KeyF4, KeyF5, KeyF6, KeyF7, KeyF8, KeyF9, KeyF10, KeyF11, KeyF12:
		code, final := 0, byte('~')
		switch ev.Key {
		case KeyF1:
			code, final = 1, 'P'
		case KeyF2:
			code, final = 1, 'Q'
		case KeyF3:
			code = 13
		case KeyF4:
			code, final = 1, 'S'
		case KeyF5:
			code = 15
		case KeyF6:
			code = 17
		case KeyF7:
			code = 18
		case KeyF8:
			code = 19
		case KeyF9:
			code = 20
		case KeyF10:
			code = 21
		case KeyF11:
			code = 23
		case KeyF12:
			code = 24
		}
		return fmt.Sprintf("\x1b[%d;%d%s%c", code, mod, eventField, final), true
	}

	code := KittyKeyCode(ev)
	if code == 0 {
		return "", false
	}
	ambiguous := ev.Key == KeyEscape || mod > 1 || flags&8 != 0 || flags&16 != 0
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
func kittyAlternateKeys(ev Event, code int) (shifted, base int) {
	if ev.Mods&ModShift != 0 {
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
		base = KittyKeyCode(Event{Key: ev.Physical})
	}
	return shifted, base
}

var shiftedPunctuation = map[byte]byte{
	'-': '_', '=': '+', '[': '{', ']': '}', '\\': '|',
	';': ':', '\'': '"', ',': '<', '.': '>', '/': '?', '`': '~',
}

// KeySequence maps a navigation or function key to the sequence an xterm
// expects, honoring DECCKM (application cursor keys) and the xterm modifier
// parameter: 1 + Shift + 2*Alt + 4*Ctrl.
func KeySequence(ev Event, appCursor bool) string {
	mod := 1
	if ev.Mods&ModShift != 0 {
		mod++
	}
	if ev.Mods&ModAlt != 0 {
		mod += 2
	}
	if ev.Mods&ModCtrl != 0 {
		mod += 4
	}
	csi := func(code int, final byte) string {
		if mod > 1 {
			return fmt.Sprintf("\x1b[%d;%d%c", code, mod, final)
		}
		return fmt.Sprintf("\x1b[%d%c", code, final)
	}
	switch ev.Key {
	case KeyEnter:
		if ev.Mods&ModAlt != 0 {
			return "\x1b\r"
		}
		return "\r"
	case KeyBackspace:
		switch {
		case ev.Mods&ModAlt != 0:
			return "\x1b\x7f"
		case ev.Mods&ModCtrl != 0:
			return "\x08"
		}
		return "\x7f"
	case KeyTab:
		if ev.Mods&ModShift != 0 {
			return "\x1b[Z"
		}
		if ev.Mods&ModAlt != 0 {
			return "\x1b\t"
		}
		return "\t"
	case KeyEscape:
		return "\x1b"
	case KeyUp, KeyDown, KeyRight, KeyLeft:
		final := byte('A')
		switch ev.Key {
		case KeyDown:
			final = 'B'
		case KeyRight:
			final = 'C'
		case KeyLeft:
			final = 'D'
		}
		if mod > 1 {
			return fmt.Sprintf("\x1b[1;%d%c", mod, final)
		}
		if appCursor {
			return "\x1bO" + string(final)
		}
		return "\x1b[" + string(final)
	case KeyHome, KeyEnd:
		final := byte('H')
		if ev.Key == KeyEnd {
			final = 'F'
		}
		if mod > 1 {
			return fmt.Sprintf("\x1b[1;%d%c", mod, final)
		}
		if appCursor {
			return "\x1bO" + string(final)
		}
		return "\x1b[" + string(final)
	case KeyInsert:
		return csi(2, '~')
	case KeyDelete:
		return csi(3, '~')
	case KeyPageUp:
		return csi(5, '~')
	case KeyPageDown:
		return csi(6, '~')
	case KeyF1, KeyF2, KeyF3, KeyF4:
		final := byte('P')
		switch ev.Key {
		case KeyF2:
			final = 'Q'
		case KeyF3:
			final = 'R'
		case KeyF4:
			final = 'S'
		}
		if mod > 1 {
			return fmt.Sprintf("\x1b[1;%d%c", mod, final)
		}
		return "\x1bO" + string(final)
	case KeyF5, KeyF6, KeyF7, KeyF8, KeyF9, KeyF10, KeyF11, KeyF12:
		code := map[Key]int{KeyF5: 15, KeyF6: 17, KeyF7: 18, KeyF8: 19, KeyF9: 20, KeyF10: 21, KeyF11: 23, KeyF12: 24}[ev.Key]
		return csi(code, '~')
	}
	return ""
}
