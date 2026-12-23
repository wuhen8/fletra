package termproto

// Kind is the kind of an input event delivered by the UI toolkit.
type Kind uint8

const (
	KindOther Kind = iota
	KindDown
	KindUp
	KindText
)

// Modifiers is a bitmask of held modifier keys.
type Modifiers uint8

const (
	ModShift Modifiers = 1 << iota
	ModAlt
	ModCtrl
	ModSuper
)

// Key identifies a logical key, independent of the UI toolkit.
type Key uint16

// Keys.
const (
	KeyUnknown Key = iota
	KeyEnter
	KeyEscape
	KeyBackspace
	KeyTab
	KeySpace
	KeyDelete
	KeyInsert
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyLeft
	KeyRight
	KeyUp
	KeyDown
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
	KeyMinus
	KeyEqual
	KeyComma
	KeyPeriod
	KeySlash
	KeySemicolon
	KeyQuote
	KeyBracketLeft
	KeyBracketRight
	KeyBackslash
	KeyBackquote
	KeyContextMenu
	Key0
	Key1
	Key2
	Key3
	Key4
	Key5
	Key6
	Key7
	Key8
	Key9
	KeyA
	KeyB
	KeyC
	KeyD
	KeyE
	KeyF
	KeyG
	KeyH
	KeyI
	KeyJ
	KeyK
	KeyL
	KeyM
	KeyN
	KeyO
	KeyP
	KeyQ
	KeyR
	KeyS
	KeyT
	KeyU
	KeyV
	KeyW
	KeyX
	KeyY
	KeyZ
)

// Code is a physical key position identified by its USB HID keyboard usage ID.
type Code uint16

const (
	CodeUnknown Code = 0

	CodeKeyA Code = iota + 3
	CodeKeyB
	CodeKeyC
	CodeKeyD
	CodeKeyE
	CodeKeyF
	CodeKeyG
	CodeKeyH
	CodeKeyI
	CodeKeyJ
	CodeKeyK
	CodeKeyL
	CodeKeyM
	CodeKeyN
	CodeKeyO
	CodeKeyP
	CodeKeyQ
	CodeKeyR
	CodeKeyS
	CodeKeyT
	CodeKeyU
	CodeKeyV
	CodeKeyW
	CodeKeyX
	CodeKeyY
	CodeKeyZ
	CodeDigit1
	CodeDigit2
	CodeDigit3
	CodeDigit4
	CodeDigit5
	CodeDigit6
	CodeDigit7
	CodeDigit8
	CodeDigit9
	CodeDigit0
	CodeEnter
	CodeEscape
	CodeBackspace
	CodeTab
	CodeSpace
	CodeMinus
	CodeEqual
	CodeBracketLeft
	CodeBracketRight
	CodeBackslash
)

const (
	CodeSemicolon Code = iota + 0x33
	CodeQuote
	CodeBackquote
	CodeComma
	CodePeriod
	CodeSlash
	CodeCapsLock
	CodeF1
	CodeF2
	CodeF3
	CodeF4
	CodeF5
	CodeF6
	CodeF7
	CodeF8
	CodeF9
	CodeF10
	CodeF11
	CodeF12
	CodePrintScreen
	CodeScrollLock
	CodePause
	CodeInsert
	CodeHome
	CodePageUp
	CodeDelete
	CodeEnd
	CodePageDown
	CodeArrowRight
	CodeArrowLeft
	CodeArrowDown
	CodeArrowUp
	CodeNumLock
	CodeNumpadDivide
	CodeNumpadMultiply
	CodeNumpadSubtract
	CodeNumpadAdd
	CodeNumpadEnter
	CodeNumpad1
	CodeNumpad2
	CodeNumpad3
	CodeNumpad4
	CodeNumpad5
	CodeNumpad6
	CodeNumpad7
	CodeNumpad8
	CodeNumpad9
	CodeNumpad0
	CodeNumpadDecimal
	CodeIntlBackslash
	CodeContextMenu
	CodePower
	CodeNumpadEqual
	CodeF13
	CodeF14
	CodeF15
	CodeF16
	CodeF17
	CodeF18
	CodeF19
	CodeF20
	CodeF21
	CodeF22
	CodeF23
	CodeF24
)

const (
	CodeAudioVolumeMute Code = iota + 0x7F
	CodeAudioVolumeUp
	CodeAudioVolumeDown
)

const (
	CodeNumpadComma Code = 0x85
	CodeIntlRo      Code = 0x87
	CodeKanaMode    Code = 0x88
	CodeIntlYen     Code = 0x89
	CodeConvert     Code = 0x8A
	CodeNonConvert  Code = 0x8B
	CodeLang1       Code = 0x90
	CodeLang2       Code = 0x91
	CodeLang3       Code = 0x92
	CodeLang4       Code = 0x93
)

const (
	CodeControlLeft Code = iota + 0xE0
	CodeShiftLeft
	CodeAltLeft
	CodeSuperLeft
	CodeControlRight
	CodeShiftRight
	CodeAltRight
	CodeSuperRight
)

// Event is one key or text input independent of the UI framework.
type Event struct {
	Kind     Kind
	Key      Key
	Code     Code
	Mods     Modifiers
	Repeat   bool
	Text     string
	Physical Key
}
