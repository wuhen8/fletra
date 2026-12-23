package termproto

import "fmt"

func Win32VirtualKey(ev Event) int {
	if vk := win32CodeVirtual(ev.Code); vk != 0 {
		return vk
	}
	k := ev.Key
	switch {
	case k >= KeyA && k <= KeyZ:
		return 0x41 + int(k-KeyA)
	case k >= Key0 && k <= Key9:
		return 0x30 + int(k-Key0)
	}
	switch ev.Code {
	case CodeShiftLeft, CodeShiftRight:
		return 0x10
	case CodeControlLeft, CodeControlRight:
		return 0x11
	case CodeAltLeft, CodeAltRight:
		return 0x12
	case CodeSuperLeft, CodeSuperRight:
		return 0x5B
	}
	switch k {
	case KeyBackspace:
		return 8
	case KeyTab:
		return 9
	case KeyEnter:
		return 13
	case KeyEscape:
		return 27
	case KeySpace:
		return 32
	case KeyPageUp:
		return 33
	case KeyPageDown:
		return 34
	case KeyEnd:
		return 35
	case KeyHome:
		return 36
	case KeyLeft:
		return 37
	case KeyUp:
		return 38
	case KeyRight:
		return 39
	case KeyDown:
		return 40
	case KeyInsert:
		return 45
	case KeyDelete:
		return 46
	case KeyF1, KeyF2, KeyF3, KeyF4, KeyF5, KeyF6, KeyF7, KeyF8, KeyF9, KeyF10, KeyF11, KeyF12:
		return 112 + int(k-KeyF1)
	case KeySemicolon:
		return 186
	case KeyEqual:
		return 187
	case KeyComma:
		return 188
	case KeyMinus:
		return 189
	case KeyPeriod:
		return 190
	case KeySlash:
		return 191
	case KeyBackquote:
		return 192
	case KeyBracketLeft:
		return 219
	case KeyBackslash:
		return 220
	case KeyBracketRight:
		return 221
	case KeyQuote:
		return 222
	case KeyContextMenu:
		return 0x5D
	}
	return 0
}

// win32CodeVirtual maps a physical key code to a Windows virtual-key code for
// keys whose meaning is the same on every layout. It is the complete set the
// UI exposes beyond letters, digits and the keys matched by Key.
func win32CodeVirtual(code Code) int {
	switch code {
	case CodeEnter:
		return 0x0D
	case CodeEscape:
		return 0x1B
	case CodeBackspace:
		return 0x08
	case CodeTab:
		return 0x09
	case CodeSpace:
		return 0x20
	case CodeCapsLock:
		return 0x14
	case CodePrintScreen:
		return 0x2C
	case CodeScrollLock:
		return 0x91
	case CodePause:
		return 0x13
	case CodeInsert:
		return 0x2D
	case CodeHome:
		return 0x24
	case CodePageUp:
		return 0x21
	case CodeDelete:
		return 0x2E
	case CodeEnd:
		return 0x23
	case CodePageDown:
		return 0x22
	case CodeArrowLeft:
		return 0x25
	case CodeArrowUp:
		return 0x26
	case CodeArrowRight:
		return 0x27
	case CodeArrowDown:
		return 0x28
	case CodeNumLock:
		return 0x90
	case CodeNumpadDivide:
		return 0x6F
	case CodeNumpadMultiply:
		return 0x6A
	case CodeNumpadSubtract:
		return 0x6D
	case CodeNumpadAdd:
		return 0x6B
	case CodeNumpadEnter:
		return 0x0D
	case CodeNumpad1:
		return 0x61
	case CodeNumpad2:
		return 0x62
	case CodeNumpad3:
		return 0x63
	case CodeNumpad4:
		return 0x64
	case CodeNumpad5:
		return 0x65
	case CodeNumpad6:
		return 0x66
	case CodeNumpad7:
		return 0x67
	case CodeNumpad8:
		return 0x68
	case CodeNumpad9:
		return 0x69
	case CodeNumpad0:
		return 0x60
	case CodeNumpadDecimal:
		return 0x6E
	case CodeNumpadEqual:
		return 0x92
	case CodeNumpadComma:
		return 0x6C
	case CodeContextMenu:
		return 0x5D
	case CodeIntlBackslash:
		return 0xE2
	case CodeIntlRo:
		return 0xC1
	case CodeIntlYen:
		return 0xD4
	case CodeKanaMode:
		return 0x15
	case CodeConvert:
		return 0x1C
	case CodeNonConvert:
		return 0x1D
	case CodeLang1:
		return 0x72
	case CodeLang2:
		return 0x73
	case CodeLang3:
		return 0x74
	case CodeLang4:
		return 0x75
	case CodePower:
		return 0x5E
	case CodeAudioVolumeMute:
		return 0xAD
	case CodeAudioVolumeDown:
		return 0xAE
	case CodeAudioVolumeUp:
		return 0xAF
	}
	switch code {
	case CodeF1:
		return 0x70
	case CodeF2:
		return 0x71
	case CodeF3:
		return 0x72
	case CodeF4:
		return 0x73
	case CodeF5:
		return 0x74
	case CodeF6:
		return 0x75
	case CodeF7:
		return 0x76
	case CodeF8:
		return 0x77
	case CodeF9:
		return 0x78
	case CodeF10:
		return 0x79
	case CodeF11:
		return 0x7A
	case CodeF12:
		return 0x7B
	case CodeF13:
		return 0x7C
	case CodeF14:
		return 0x7D
	case CodeF15:
		return 0x7E
	case CodeF16:
		return 0x7F
	case CodeF17:
		return 0x80
	case CodeF18:
		return 0x81
	case CodeF19:
		return 0x82
	case CodeF20:
		return 0x83
	case CodeF21:
		return 0x84
	case CodeF22:
		return 0x85
	case CodeF23:
		return 0x86
	case CodeF24:
		return 0x87
	}
	return 0
}

func Win32Unicode(ev Event) int {
	if ev.Kind == KindText && ev.Text != "" {
		r := []rune(ev.Text)
		if len(r) > 0 {
			return int(r[0])
		}
	}
	switch {
	case ev.Key >= KeyA && ev.Key <= KeyZ:
		return int('a' + ev.Key - KeyA)
	case ev.Key >= Key0 && ev.Key <= Key9:
		return int('0' + ev.Key - Key0)
	}
	switch ev.Key {
	case KeySpace:
		return 32
	case KeyEnter:
		return 13
	case KeyTab:
		return 9
	case KeyBackspace:
		return 8
	case KeyEscape:
		return 27
	}
	return 0
}

// Win32ScanCode maps a physical key to the PC scan code Windows programs
// receive. The UI gives us physical keys, so arrows and modifiers can carry
// the codes that applications reading scan codes expect instead of a zero.
func Win32ScanCode(ev Event) int {
	if sc := win32CodeScan(ev.Code); sc != 0 {
		return sc
	}
	switch ev.Key {
	case KeyEscape:
		return 0x01
	case KeyBackspace:
		return 0x0E
	case KeyTab:
		return 0x0F
	case KeyEnter:
		return 0x1C
	case KeySpace:
		return 0x39
	case KeyLeft:
		return 0x4B
	case KeyRight:
		return 0x4D
	case KeyUp:
		return 0x48
	case KeyDown:
		return 0x50
	case KeyHome:
		return 0x47
	case KeyEnd:
		return 0x4F
	case KeyPageUp:
		return 0x49
	case KeyPageDown:
		return 0x51
	case KeyInsert:
		return 0x52
	case KeyDelete:
		return 0x53
	}
	if ev.Key >= KeyA && ev.Key <= KeyZ {
		row := []int{0x1E, 0x30, 0x2E, 0x20, 0x12, 0x21, 0x22, 0x23, 0x17, 0x24, 0x25, 0x26, 0x32, 0x31, 0x18, 0x19, 0x10, 0x13, 0x1F, 0x14, 0x16, 0x2F, 0x11, 0x2D, 0x15, 0x2C}
		return row[int(ev.Key-KeyA)]
	}
	if ev.Key >= Key0 && ev.Key <= Key9 {
		row := []int{0x0B, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0A}
		return row[int(ev.Key-Key0)]
	}
	if ev.Key >= KeyF1 && ev.Key <= KeyF12 {
		row := []int{0x3B, 0x3C, 0x3D, 0x3E, 0x3F, 0x40, 0x41, 0x42, 0x43, 0x44, 0x57, 0x58}
		return row[int(ev.Key-KeyF1)]
	}
	switch ev.Key {
	case KeySemicolon:
		return 0x27
	case KeyEqual:
		return 0x0D
	case KeyComma:
		return 0x33
	case KeyMinus:
		return 0x0C
	case KeyPeriod:
		return 0x34
	case KeySlash:
		return 0x35
	case KeyBackquote:
		return 0x29
	case KeyBracketLeft:
		return 0x1A
	case KeyBackslash:
		return 0x2B
	case KeyBracketRight:
		return 0x1B
	case KeyQuote:
		return 0x28
	}
	return 0
}

// win32CodeScan maps physical keys to their PC set-1 scan codes. Keys with
// no scan code on a PC keyboard (media and browser keys) return 0, which
// win32-input-mode accepts.
func win32CodeScan(code Code) int {
	switch code {
	case CodeEscape:
		return 0x01
	case CodeBackspace:
		return 0x0E
	case CodeTab:
		return 0x0F
	case CodeEnter:
		return 0x1C
	case CodeSpace:
		return 0x39
	case CodeCapsLock:
		return 0x3A
	case CodePrintScreen:
		return 0x37
	case CodeScrollLock:
		return 0x46
	case CodePause:
		return 0x45
	case CodeInsert:
		return 0x52
	case CodeHome:
		return 0x47
	case CodePageUp:
		return 0x49
	case CodeDelete:
		return 0x53
	case CodeEnd:
		return 0x4F
	case CodePageDown:
		return 0x51
	case CodeArrowLeft:
		return 0x4B
	case CodeArrowUp:
		return 0x48
	case CodeArrowRight:
		return 0x4D
	case CodeArrowDown:
		return 0x50
	case CodeNumLock:
		return 0x45
	case CodeNumpadDivide:
		return 0x35
	case CodeNumpadMultiply:
		return 0x37
	case CodeNumpadSubtract:
		return 0x4A
	case CodeNumpadAdd:
		return 0x4E
	case CodeNumpadEnter:
		return 0x1C
	case CodeNumpad1:
		return 0x4F
	case CodeNumpad2:
		return 0x50
	case CodeNumpad3:
		return 0x51
	case CodeNumpad4:
		return 0x4B
	case CodeNumpad5:
		return 0x4C
	case CodeNumpad6:
		return 0x4D
	case CodeNumpad7:
		return 0x47
	case CodeNumpad8:
		return 0x48
	case CodeNumpad9:
		return 0x49
	case CodeNumpad0:
		return 0x52
	case CodeNumpadDecimal:
		return 0x53
	case CodeNumpadEqual:
		return 0x59
	case CodeNumpadComma:
		return 0x7E
	case CodeContextMenu:
		return 0x5D
	case CodeIntlBackslash:
		return 0x56
	case CodeIntlRo:
		return 0x73
	case CodeIntlYen:
		return 0x7D
	case CodeKanaMode:
		return 0x70
	case CodeConvert:
		return 0x79
	case CodeNonConvert:
		return 0x7B
	case CodePower:
		return 0x5E
	}
	switch code {
	case CodeF1:
		return 0x3B
	case CodeF2:
		return 0x3C
	case CodeF3:
		return 0x3D
	case CodeF4:
		return 0x3E
	case CodeF5:
		return 0x3F
	case CodeF6:
		return 0x40
	case CodeF7:
		return 0x41
	case CodeF8:
		return 0x42
	case CodeF9:
		return 0x43
	case CodeF10:
		return 0x44
	case CodeF11:
		return 0x57
	case CodeF12:
		return 0x58
	case CodeF13:
		return 0x64
	case CodeF14:
		return 0x65
	case CodeF15:
		return 0x66
	case CodeF16:
		return 0x67
	case CodeF17:
		return 0x68
	case CodeF18:
		return 0x69
	case CodeF19:
		return 0x6A
	case CodeF20:
		return 0x6B
	case CodeF21:
		return 0x6C
	case CodeF22:
		return 0x6D
	case CodeF23:
		return 0x6E
	case CodeF24:
		return 0x6F
	}
	return 0
}

// Win32ControlState sets the side-aware control bits of win32-input-mode.
// Bit 0x01 is right Alt, 0x02 left Alt, 0x04 right Ctrl, 0x08 left Ctrl.
func Win32ControlState(ev Event) int {
	var cs int
	if ev.Mods&ModShift != 0 {
		cs |= 0x10
	}
	if ev.Mods&ModCtrl != 0 {
		if ev.Code == CodeControlRight {
			cs |= 0x04
		} else {
			cs |= 0x08
		}
	}
	if ev.Mods&ModAlt != 0 {
		if ev.Code == CodeAltRight {
			cs |= 0x01
		} else {
			cs |= 0x02
		}
	}
	return cs
}

// Win32KeyPacket encodes one win32-input-mode event:
// CSI Vk;Sc;Uc;Kd;Cs;Rc _
func Win32KeyPacket(ev Event) ([]byte, bool) {
	if ev.Kind != KindDown && ev.Kind != KindUp && ev.Kind != KindText {
		return nil, false
	}
	vk, uc := Win32VirtualKey(ev), Win32Unicode(ev)
	if vk == 0 && uc == 0 {
		return nil, false
	}
	down := 1
	if ev.Kind == KindUp {
		down = 0
	}
	repeat := 1
	return []byte(fmt.Sprintf("\x1b[%d;%d;%d;%d;%d;%d_", vk, Win32ScanCode(ev), uc, down, Win32ControlState(ev), repeat)), true
}
