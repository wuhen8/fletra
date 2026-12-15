package term

import (
	"unicode/utf8"
)

const (
	stGround = iota
	stEsc
	stEscInter
	stCSI
	stOSC
	stOSCEsc
	stString
	stStringEsc
)

type parser struct {
	state          int
	buf            []byte // CSI body, OSC payload or string data
	esc            []byte // ESC intermediates
	utf8           []byte // incomplete UTF-8 sequence
	charset        byte   // pending G0-G3 selector
	stringKind     byte   // 'P' DCS, '_' APC, '^' PM, 'X' SOS
	stringOverflow bool
	oscOverflow    bool
}

func (p *parser) resetSequence() {
	p.state = stGround
	p.buf = p.buf[:0]
	p.esc = p.esc[:0]
	p.oscOverflow = false
}

// dispatchOSC hands a complete OSC payload to the emulator. A payload that hit
// the length cap is dropped whole instead of being parsed half-way. The
// scratch buffer is released after a large payload so one pasted image does
// not keep megabytes pinned for the rest of the session.
func (p *parser) dispatchOSC(e *Emulator) {
	if !p.oscOverflow && len(p.buf) > 0 {
		e.handleOSC(p.buf)
	}
	p.oscOverflow = false
	if cap(p.buf) > 1<<20 {
		p.buf = nil
	} else {
		p.buf = p.buf[:0]
	}
}

func (p *parser) feed(e *Emulator, data []byte) {
	i := 0
	for i < len(data) {
		b := data[i]
		switch p.state {
		case stGround:
			switch {
			case b == 0x1b:
				p.state = stEsc
				p.esc = p.esc[:0]
				i++
			case b < 0x20 || b == 0x7f:
				e.control(b)
				i++
			case b < 0x80:
				p.utf8 = p.utf8[:0]
				e.printRune(rune(b))
				i++
			default:
				// Complete a UTF-8 sequence split across Write calls.
				if len(p.utf8) > 0 {
					p.utf8 = append(p.utf8, b)
					i++
					if !utf8.FullRune(p.utf8) {
						continue
					}
					r, size := utf8.DecodeRune(p.utf8)
					if r == utf8.RuneError && size <= 1 {
						e.printRune(0xfffd)
					} else {
						e.printRune(r)
					}
					p.utf8 = p.utf8[:0]
					continue
				}
				if !utf8.FullRune(data[i:]) {
					p.utf8 = append(p.utf8[:0], data[i:]...)
					return
				}
				r, size := utf8.DecodeRune(data[i:])
				if r == utf8.RuneError && size <= 1 {
					e.printRune(0xfffd)
					i++
				} else {
					e.printRune(r)
					i += size
				}
			}

		case stEsc:
			switch {
			case b == '[':
				p.state = stCSI
				p.buf = p.buf[:0]
				i++
			case b == ']':
				p.state = stOSC
				p.buf = p.buf[:0]
				p.oscOverflow = false
				i++
			case b == 'P' || b == '_' || b == '^' || b == 'X':
				p.state = stString
				p.stringKind = b
				p.stringOverflow = false
				p.buf = p.buf[:0]
				i++
			case b == '(' || b == ')' || b == '*' || b == '+':
				p.charset = b
				p.state = stEscInter
				p.esc = p.esc[:0]
				i++
			case b >= 0x20 && b <= 0x2f:
				p.esc = append(p.esc[:0], b)
				p.state = stEscInter
				i++
			default:
				p.dispatchESC(e, b, nil)
				p.state = stGround
				i++
			}

		case stEscInter:
			if b >= 0x30 && b <= 0x7e {
				if p.charset == '(' || p.charset == ')' || p.charset == '*' || p.charset == '+' {
					e.setCharset(map[byte]int{'(': 0, ')': 1, '*': 2, '+': 3}[p.charset], b == '0' || b == '2')
				} else {
					p.dispatchESC(e, b, p.esc)
				}
				p.charset = 0
				p.state = stGround
				i++
				continue
			}
			if b == 0x1b {
				p.state = stEsc
				p.esc = p.esc[:0]
				i++
				continue
			}
			if len(p.esc) < 4 {
				p.esc = append(p.esc, b)
			}
			i++

		case stCSI:
			if b >= 0x40 && b <= 0x7e {
				e.handleCSI(p.buf, b)
				p.buf = p.buf[:0]
				p.state = stGround
				i++
				continue
			}
			if b == 0x1b {
				p.state = stEsc
				p.buf = p.buf[:0]
				i++
				continue
			}
			if b == 0x18 || b == 0x1a {
				p.state = stGround
				p.buf = p.buf[:0]
				i++
				continue
			}
			if b < 0x20 {
				e.control(b)
				i++
				continue
			}
			if len(p.buf) < 512 {
				p.buf = append(p.buf, b)
			}
			i++

		case stOSC:
			switch b {
			case 0x07:
				p.dispatchOSC(e)
				p.state = stGround
				i++
			case 0x1b:
				p.state = stOSCEsc
				i++
			default:
				if len(p.buf) < 16<<20 {
					p.buf = append(p.buf, b)
				} else {
					// Dropping the tail turns an image or hyperlink payload
					// into garbage, so the whole sequence is discarded.
					p.oscOverflow = true
				}
				i++
			}

		case stOSCEsc:
			if b == '\\' {
				p.dispatchOSC(e)
				p.state = stGround
				i++
				continue
			}
			if p.oscOverflow || len(p.buf) >= 16<<20 {
				p.oscOverflow = true
			} else {
				p.buf = append(p.buf, 0x1b, b)
			}
			p.state = stOSC
			i++

		case stString, stStringEsc:
			if p.state == stString && b == 0x1b {
				p.state = stStringEsc
				i++
				continue
			}
			if p.state == stStringEsc && b == '\\' {
				if !p.stringOverflow {
					e.handleString(p.stringKind, p.buf)
				}
				p.buf = p.buf[:0]
				p.state = stGround
				i++
				continue
			}
			if p.state == stStringEsc {
				p.state = stString
			}
			if b == 0x18 || b == 0x1a {
				p.state = stGround
				p.buf = p.buf[:0]
				i++
				continue
			}
			if len(p.buf) < 16<<20 {
				p.buf = append(p.buf, b)
			} else {
				p.stringOverflow = true
			}
			i++
		}
	}
}

func (p *parser) dispatchESC(e *Emulator, final byte, inter []byte) {
	switch final {
	case '7':
		e.saveCursor()
	case '8':
		if len(inter) > 0 && inter[0] == '#' {
			e.scr.alignmentPattern()
		} else {
			e.restoreCursor()
		}
	case 'D':
		e.scr.index()
	case 'E':
		e.scr.index()
		e.scr.carriageReturn()
	case 'M':
		e.scr.reverseIndex()
	case 'H':
		e.scr.setTab()
	case 'n':
		e.setShift(2)
	case 'o':
		e.setShift(3)
	case 'N':
		e.single = 2
	case 'O':
		e.single = 3
	case 'c':
		e.Reset()
	case '=':
	case '>':
	case '\\':
	}
}
