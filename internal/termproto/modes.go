package termproto

import (
	"strconv"
	"strings"
)

// termRemoteModes mirrors the DEC private modes that decide where a wheel
// notch belongs. The VT emulator accepts them but does not expose them, and a
// terminal has to know them before it can tell a full-screen program's own
// scrolling apart from its local scrollback.
type RemoteModes struct {
	AppCursor   bool
	MouseX10    bool
	MouseNormal bool
	MouseButton bool
	MouseAny    bool
	SGR         bool
	URXVT       bool
	UTF8Mouse   bool
	Bracketed   bool
	Win32       bool
	Focus       bool
	AltScroll   bool
	seq         []byte
}

func (m *RemoteModes) Reset() {
	// xterm's alternateScroll is on by default; DECSET 1007 only exists to
	// turn it off again. Application cursor keys are off until DECSET 1.
	*m = RemoteModes{AltScroll: true}
}

func (m *RemoteModes) Reporting() bool {
	return m.MouseX10 || m.MouseNormal || m.MouseButton || m.MouseAny
}

// scan consumes terminal output and records the private-mode changes in it.
// Escape sequences can be split across reads, so an unfinished sequence is
// kept for the next call.
func (m *RemoteModes) Scan(p []byte) {
	for _, b := range p {
		switch len(m.seq) {
		case 0:
			if b == 0x1b {
				m.seq = append(m.seq, b)
			}
		case 1:
			if b == '[' {
				m.seq = append(m.seq, b)
			} else {
				m.seq = m.seq[:0]
			}
		default:
			m.seq = append(m.seq, b)
			if b >= 0x40 && b <= 0x7e {
				m.apply(m.seq)
				m.seq = m.seq[:0]
			} else if len(m.seq) > 64 {
				m.seq = m.seq[:0]
			}
		}
	}
}

func (m *RemoteModes) apply(seq []byte) {
	if len(seq) < 4 || seq[1] != '[' || seq[2] != '?' {
		return
	}
	on := seq[len(seq)-1] == 'h'
	if !on && seq[len(seq)-1] != 'l' {
		return
	}
	for _, field := range strings.Split(string(seq[3:len(seq)-1]), ";") {
		n, err := strconv.Atoi(field)
		if err != nil {
			continue
		}
		switch n {
		case 1:
			m.AppCursor = on
		case 9:
			m.MouseX10 = on
		case 1000:
			m.MouseNormal = on
		case 1002:
			m.MouseButton = on
		case 1004:
			m.Focus = on
		case 1003:
			m.MouseAny = on
		case 1006:
			m.SGR = on
		case 1005:
			m.UTF8Mouse = on
		case 1015:
			m.URXVT = on
		case 2004:
			m.Bracketed = on
		case 9001:
			m.Win32 = on
		case 1007:
			m.AltScroll = on
		}
	}
}
