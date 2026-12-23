package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

func win32VirtualKey(ev ui.InputEvent) int {
	if vk := win32CodeVirtual(ev.Code); vk != 0 {
		return vk
	}
	k := ev.Key
	switch {
	case k >= ui.KeyA && k <= ui.KeyZ:
		return 0x41 + int(k-ui.KeyA)
	case k >= ui.Key0 && k <= ui.Key9:
		return 0x30 + int(k-ui.Key0)
	}
	switch ev.Code {
	case ui.CodeShiftLeft, ui.CodeShiftRight:
		return 0x10
	case ui.CodeControlLeft, ui.CodeControlRight:
		return 0x11
	case ui.CodeAltLeft, ui.CodeAltRight:
		return 0x12
	case ui.CodeSuperLeft, ui.CodeSuperRight:
		return 0x5B
	}
	switch k {
	case ui.KeyBackspace:
		return 8
	case ui.KeyTab:
		return 9
	case ui.KeyEnter:
		return 13
	case ui.KeyEscape:
		return 27
	case ui.KeySpace:
		return 32
	case ui.KeyPageUp:
		return 33
	case ui.KeyPageDown:
		return 34
	case ui.KeyEnd:
		return 35
	case ui.KeyHome:
		return 36
	case ui.KeyLeft:
		return 37
	case ui.KeyUp:
		return 38
	case ui.KeyRight:
		return 39
	case ui.KeyDown:
		return 40
	case ui.KeyInsert:
		return 45
	case ui.KeyDelete:
		return 46
	case ui.KeyF1, ui.KeyF2, ui.KeyF3, ui.KeyF4, ui.KeyF5, ui.KeyF6, ui.KeyF7, ui.KeyF8, ui.KeyF9, ui.KeyF10, ui.KeyF11, ui.KeyF12:
		return 112 + int(k-ui.KeyF1)
	case ui.KeySemicolon:
		return 186
	case ui.KeyEqual:
		return 187
	case ui.KeyComma:
		return 188
	case ui.KeyMinus:
		return 189
	case ui.KeyPeriod:
		return 190
	case ui.KeySlash:
		return 191
	case ui.KeyBackquote:
		return 192
	case ui.KeyBracketLeft:
		return 219
	case ui.KeyBackslash:
		return 220
	case ui.KeyBracketRight:
		return 221
	case ui.KeyQuote:
		return 222
	case ui.KeyContextMenu:
		return 0x5D
	}
	return 0
}

// win32CodeVirtual maps a physical key code to a Windows virtual-key code for
// keys whose meaning is the same on every layout. It is the complete set the
// UI exposes beyond letters, digits and the keys matched by Key.
func win32CodeVirtual(code ui.KeyCode) int {
	switch code {
	case ui.CodeEnter:
		return 0x0D
	case ui.CodeEscape:
		return 0x1B
	case ui.CodeBackspace:
		return 0x08
	case ui.CodeTab:
		return 0x09
	case ui.CodeSpace:
		return 0x20
	case ui.CodeCapsLock:
		return 0x14
	case ui.CodePrintScreen:
		return 0x2C
	case ui.CodeScrollLock:
		return 0x91
	case ui.CodePause:
		return 0x13
	case ui.CodeInsert:
		return 0x2D
	case ui.CodeHome:
		return 0x24
	case ui.CodePageUp:
		return 0x21
	case ui.CodeDelete:
		return 0x2E
	case ui.CodeEnd:
		return 0x23
	case ui.CodePageDown:
		return 0x22
	case ui.CodeArrowLeft:
		return 0x25
	case ui.CodeArrowUp:
		return 0x26
	case ui.CodeArrowRight:
		return 0x27
	case ui.CodeArrowDown:
		return 0x28
	case ui.CodeNumLock:
		return 0x90
	case ui.CodeNumpadDivide:
		return 0x6F
	case ui.CodeNumpadMultiply:
		return 0x6A
	case ui.CodeNumpadSubtract:
		return 0x6D
	case ui.CodeNumpadAdd:
		return 0x6B
	case ui.CodeNumpadEnter:
		return 0x0D
	case ui.CodeNumpad1:
		return 0x61
	case ui.CodeNumpad2:
		return 0x62
	case ui.CodeNumpad3:
		return 0x63
	case ui.CodeNumpad4:
		return 0x64
	case ui.CodeNumpad5:
		return 0x65
	case ui.CodeNumpad6:
		return 0x66
	case ui.CodeNumpad7:
		return 0x67
	case ui.CodeNumpad8:
		return 0x68
	case ui.CodeNumpad9:
		return 0x69
	case ui.CodeNumpad0:
		return 0x60
	case ui.CodeNumpadDecimal:
		return 0x6E
	case ui.CodeNumpadEqual:
		return 0x92
	case ui.CodeNumpadComma:
		return 0x6C
	case ui.CodeContextMenu:
		return 0x5D
	case ui.CodeIntlBackslash:
		return 0xE2
	case ui.CodeIntlRo:
		return 0xC1
	case ui.CodeIntlYen:
		return 0xD4
	case ui.CodeKanaMode:
		return 0x15
	case ui.CodeConvert:
		return 0x1C
	case ui.CodeNonConvert:
		return 0x1D
	case ui.CodeLang1:
		return 0x72
	case ui.CodeLang2:
		return 0x73
	case ui.CodeLang3:
		return 0x74
	case ui.CodeLang4:
		return 0x75
	case ui.CodePower:
		return 0x5E
	case ui.CodeAudioVolumeMute:
		return 0xAD
	case ui.CodeAudioVolumeDown:
		return 0xAE
	case ui.CodeAudioVolumeUp:
		return 0xAF
	}
	switch code {
	case ui.CodeF1:
		return 0x70
	case ui.CodeF2:
		return 0x71
	case ui.CodeF3:
		return 0x72
	case ui.CodeF4:
		return 0x73
	case ui.CodeF5:
		return 0x74
	case ui.CodeF6:
		return 0x75
	case ui.CodeF7:
		return 0x76
	case ui.CodeF8:
		return 0x77
	case ui.CodeF9:
		return 0x78
	case ui.CodeF10:
		return 0x79
	case ui.CodeF11:
		return 0x7A
	case ui.CodeF12:
		return 0x7B
	case ui.CodeF13:
		return 0x7C
	case ui.CodeF14:
		return 0x7D
	case ui.CodeF15:
		return 0x7E
	case ui.CodeF16:
		return 0x7F
	case ui.CodeF17:
		return 0x80
	case ui.CodeF18:
		return 0x81
	case ui.CodeF19:
		return 0x82
	case ui.CodeF20:
		return 0x83
	case ui.CodeF21:
		return 0x84
	case ui.CodeF22:
		return 0x85
	case ui.CodeF23:
		return 0x86
	case ui.CodeF24:
		return 0x87
	}
	return 0
}

func win32Unicode(ev ui.InputEvent) int {
	if ev.Kind == ui.InputText && ev.Text != "" {
		r := []rune(ev.Text)
		if len(r) > 0 {
			return int(r[0])
		}
	}
	switch {
	case ev.Key >= ui.KeyA && ev.Key <= ui.KeyZ:
		return int('a' + ev.Key - ui.KeyA)
	case ev.Key >= ui.Key0 && ev.Key <= ui.Key9:
		return int('0' + ev.Key - ui.Key0)
	}
	switch ev.Key {
	case ui.KeySpace:
		return 32
	case ui.KeyEnter:
		return 13
	case ui.KeyTab:
		return 9
	case ui.KeyBackspace:
		return 8
	case ui.KeyEscape:
		return 27
	}
	return 0
}

// win32ScanCode maps a physical key to the PC scan code Windows programs
// receive. The UI gives us physical keys, so arrows and modifiers can carry
// the codes that applications reading scan codes expect instead of a zero.
func win32ScanCode(ev ui.InputEvent) int {
	if sc := win32CodeScan(ev.Code); sc != 0 {
		return sc
	}
	switch ev.Key {
	case ui.KeyEscape:
		return 0x01
	case ui.KeyBackspace:
		return 0x0E
	case ui.KeyTab:
		return 0x0F
	case ui.KeyEnter:
		return 0x1C
	case ui.KeySpace:
		return 0x39
	case ui.KeyLeft:
		return 0x4B
	case ui.KeyRight:
		return 0x4D
	case ui.KeyUp:
		return 0x48
	case ui.KeyDown:
		return 0x50
	case ui.KeyHome:
		return 0x47
	case ui.KeyEnd:
		return 0x4F
	case ui.KeyPageUp:
		return 0x49
	case ui.KeyPageDown:
		return 0x51
	case ui.KeyInsert:
		return 0x52
	case ui.KeyDelete:
		return 0x53
	}
	if ev.Key >= ui.KeyA && ev.Key <= ui.KeyZ {
		row := []int{0x1E, 0x30, 0x2E, 0x20, 0x12, 0x21, 0x22, 0x23, 0x17, 0x24, 0x25, 0x26, 0x32, 0x31, 0x18, 0x19, 0x10, 0x13, 0x1F, 0x14, 0x16, 0x2F, 0x11, 0x2D, 0x15, 0x2C}
		return row[int(ev.Key-ui.KeyA)]
	}
	if ev.Key >= ui.Key0 && ev.Key <= ui.Key9 {
		row := []int{0x0B, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0A}
		return row[int(ev.Key-ui.Key0)]
	}
	if ev.Key >= ui.KeyF1 && ev.Key <= ui.KeyF12 {
		row := []int{0x3B, 0x3C, 0x3D, 0x3E, 0x3F, 0x40, 0x41, 0x42, 0x43, 0x44, 0x57, 0x58}
		return row[int(ev.Key-ui.KeyF1)]
	}
	switch ev.Key {
	case ui.KeySemicolon:
		return 0x27
	case ui.KeyEqual:
		return 0x0D
	case ui.KeyComma:
		return 0x33
	case ui.KeyMinus:
		return 0x0C
	case ui.KeyPeriod:
		return 0x34
	case ui.KeySlash:
		return 0x35
	case ui.KeyBackquote:
		return 0x29
	case ui.KeyBracketLeft:
		return 0x1A
	case ui.KeyBackslash:
		return 0x2B
	case ui.KeyBracketRight:
		return 0x1B
	case ui.KeyQuote:
		return 0x28
	}
	return 0
}

// win32CodeScan maps physical keys to their PC set-1 scan codes. Keys with
// no scan code on a PC keyboard (media and browser keys) return 0, which
// win32-input-mode accepts.
func win32CodeScan(code ui.KeyCode) int {
	switch code {
	case ui.CodeEscape:
		return 0x01
	case ui.CodeBackspace:
		return 0x0E
	case ui.CodeTab:
		return 0x0F
	case ui.CodeEnter:
		return 0x1C
	case ui.CodeSpace:
		return 0x39
	case ui.CodeCapsLock:
		return 0x3A
	case ui.CodePrintScreen:
		return 0x37
	case ui.CodeScrollLock:
		return 0x46
	case ui.CodePause:
		return 0x45
	case ui.CodeInsert:
		return 0x52
	case ui.CodeHome:
		return 0x47
	case ui.CodePageUp:
		return 0x49
	case ui.CodeDelete:
		return 0x53
	case ui.CodeEnd:
		return 0x4F
	case ui.CodePageDown:
		return 0x51
	case ui.CodeArrowLeft:
		return 0x4B
	case ui.CodeArrowUp:
		return 0x48
	case ui.CodeArrowRight:
		return 0x4D
	case ui.CodeArrowDown:
		return 0x50
	case ui.CodeNumLock:
		return 0x45
	case ui.CodeNumpadDivide:
		return 0x35
	case ui.CodeNumpadMultiply:
		return 0x37
	case ui.CodeNumpadSubtract:
		return 0x4A
	case ui.CodeNumpadAdd:
		return 0x4E
	case ui.CodeNumpadEnter:
		return 0x1C
	case ui.CodeNumpad1:
		return 0x4F
	case ui.CodeNumpad2:
		return 0x50
	case ui.CodeNumpad3:
		return 0x51
	case ui.CodeNumpad4:
		return 0x4B
	case ui.CodeNumpad5:
		return 0x4C
	case ui.CodeNumpad6:
		return 0x4D
	case ui.CodeNumpad7:
		return 0x47
	case ui.CodeNumpad8:
		return 0x48
	case ui.CodeNumpad9:
		return 0x49
	case ui.CodeNumpad0:
		return 0x52
	case ui.CodeNumpadDecimal:
		return 0x53
	case ui.CodeNumpadEqual:
		return 0x59
	case ui.CodeNumpadComma:
		return 0x7E
	case ui.CodeContextMenu:
		return 0x5D
	case ui.CodeIntlBackslash:
		return 0x56
	case ui.CodeIntlRo:
		return 0x73
	case ui.CodeIntlYen:
		return 0x7D
	case ui.CodeKanaMode:
		return 0x70
	case ui.CodeConvert:
		return 0x79
	case ui.CodeNonConvert:
		return 0x7B
	case ui.CodePower:
		return 0x5E
	}
	switch code {
	case ui.CodeF1:
		return 0x3B
	case ui.CodeF2:
		return 0x3C
	case ui.CodeF3:
		return 0x3D
	case ui.CodeF4:
		return 0x3E
	case ui.CodeF5:
		return 0x3F
	case ui.CodeF6:
		return 0x40
	case ui.CodeF7:
		return 0x41
	case ui.CodeF8:
		return 0x42
	case ui.CodeF9:
		return 0x43
	case ui.CodeF10:
		return 0x44
	case ui.CodeF11:
		return 0x57
	case ui.CodeF12:
		return 0x58
	case ui.CodeF13:
		return 0x64
	case ui.CodeF14:
		return 0x65
	case ui.CodeF15:
		return 0x66
	case ui.CodeF16:
		return 0x67
	case ui.CodeF17:
		return 0x68
	case ui.CodeF18:
		return 0x69
	case ui.CodeF19:
		return 0x6A
	case ui.CodeF20:
		return 0x6B
	case ui.CodeF21:
		return 0x6C
	case ui.CodeF22:
		return 0x6D
	case ui.CodeF23:
		return 0x6E
	case ui.CodeF24:
		return 0x6F
	}
	return 0
}

// win32ControlState sets the side-aware control bits of win32-input-mode.
// Bit 0x01 is right Alt, 0x02 left Alt, 0x04 right Ctrl, 0x08 left Ctrl.
func win32ControlState(ev ui.InputEvent) int {
	var cs int
	if ev.Mods&ui.Shift != 0 {
		cs |= 0x10
	}
	if ev.Mods&ui.Ctrl != 0 {
		if ev.Code == ui.CodeControlRight {
			cs |= 0x04
		} else {
			cs |= 0x08
		}
	}
	if ev.Mods&ui.Alt != 0 {
		if ev.Code == ui.CodeAltRight {
			cs |= 0x01
		} else {
			cs |= 0x02
		}
	}
	return cs
}

// win32KeyPacket encodes one win32-input-mode event:
// CSI Vk;Sc;Uc;Kd;Cs;Rc _
func win32KeyPacket(ev ui.InputEvent) ([]byte, bool) {
	if ev.Kind != ui.InputKeyDown && ev.Kind != ui.InputKeyUp && ev.Kind != ui.InputText {
		return nil, false
	}
	vk, uc := win32VirtualKey(ev), win32Unicode(ev)
	if vk == 0 && uc == 0 {
		return nil, false
	}
	down := 1
	if ev.Kind == ui.InputKeyUp {
		down = 0
	}
	repeat := 1
	return []byte(fmt.Sprintf("\x1b[%d;%d;%d;%d;%d;%d_", vk, win32ScanCode(ev), uc, down, win32ControlState(ev), repeat)), true
}
