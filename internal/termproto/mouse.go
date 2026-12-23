package termproto

import "fmt"

// XtermMouseButton maps UI button order (0 primary, 1 secondary, 2 middle)
// to X10/SGR button numbers (0 left, 1 middle, 2 right).
func XtermMouseButton(b int) (int, bool) {
	switch b {
	case 0:
		return 0, true
	case 1:
		return 2, true
	case 2:
		return 1, true
	}
	return 0, false
}

// MouseUTF8 encodes X10 mouse bytes as UTF-8 code points, the 1005 encoding
// used by terminals that need coordinates beyond 223 columns.
func MouseUTF8(button, col, row int) []byte {
	out := []byte("\x1b[M")
	for _, r := range []rune{rune(32 + button), rune(33 + col), rune(33 + row)} {
		out = append(out, string(r)...)
	}
	return out
}

// WheelMouseBytes encodes one wheel notch using the active mouse encoding.
func WheelMouseBytes(up bool, col, row int, modes *RemoteModes) []byte {
	button := 64
	if !up {
		button = 65
	}
	if modes != nil && modes.SGR {
		return []byte(fmt.Sprintf("\x1b[<%d;%d;%dM", button, col+1, row+1))
	}
	if modes != nil && modes.URXVT {
		return []byte(fmt.Sprintf("\x1b[%d;%d;%dM", button+32, col+1, row+1))
	}
	return []byte{0x1b, '[', 'M', byte(32 + button), byte(32 + col + 1), byte(32 + row + 1)}
}

// MouseReport encodes one press, motion or release report using SGR when the
// program enabled it, URXVT, UTF-8 or X10 otherwise. ok is false when the
// active modes say the event must not be reported.
func MouseReport(button, col, row int, motion, release bool, modes *RemoteModes) ([]byte, bool) {
	if modes == nil || !modes.Reporting() {
		return nil, false
	}
	if motion && !modes.MouseButton && !modes.MouseAny {
		return nil, false
	}
	if release && modes.MouseX10 && !modes.MouseNormal && !modes.MouseButton && !modes.MouseAny {
		return nil, false
	}
	b := button
	if motion {
		b |= 32
	}
	if modes.SGR {
		final := byte('M')
		if release {
			final = 'm'
		}
		return []byte(fmt.Sprintf("\x1b[<%d;%d;%d%c", b, col+1, row+1, final)), true
	}
	if modes.URXVT {
		if release {
			b = 3
		}
		return []byte(fmt.Sprintf("\x1b[%d;%d;%dM", b+32, col+1, row+1)), true
	}
	if modes.UTF8Mouse {
		if release {
			b = 3
		}
		return MouseUTF8(b, col, row), true
	}
	if release {
		b = 3
	}
	if col > 222 {
		col = 222
	}
	if row > 222 {
		row = 222
	}
	return []byte{0x1b, '[', 'M', byte(32 + b), byte(33 + col), byte(33 + row)}, true
}

// PasteBytes wraps pasted text in bracketed-paste markers when enabled.
func PasteBytes(text string, bracketed bool) []byte {
	if bracketed {
		return []byte("\x1b[200~" + text + "\x1b[201~")
	}
	return []byte(text)
}
