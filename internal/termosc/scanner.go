package termosc

import "strings"

// Scanner extracts OSC strings from a terminal byte stream. It is stateful
// across writes, so sequences split between chunks are still assembled.
type Scanner struct {
	state int
	buf   []byte
	drop  bool
}

const (
	stateIdle = iota
	stateEsc
	stateBody
	stateEscInBody
)

// Reset forgets any partial sequence.
func (s *Scanner) Reset() {
	s.state = stateIdle
	s.buf = s.buf[:0]
	s.drop = false
}

// Scan consumes bytes and calls handle for every complete OSC sequence with
// its numeric code and payload.
func (s *Scanner) Scan(p []byte, handle func(code int, payload string)) {
	for _, b := range p {
		switch s.state {
		case stateIdle:
			if b == 0x1b {
				s.state = stateEsc
			}
		case stateEsc:
			if b == ']' {
				s.state = stateBody
				s.buf = s.buf[:0]
				s.drop = false
			} else if b != 0x1b {
				s.state = stateIdle
			}
		case stateBody:
			switch b {
			case 0x07:
				s.dispatch(handle)
			case 0x1b:
				s.state = stateEscInBody
			default:
				if !s.drop {
					if len(s.buf) >= 128*1024 {
						s.drop = true
						s.buf = s.buf[:0]
					} else {
						s.buf = append(s.buf, b)
					}
				}
			}
		case stateEscInBody:
			if b == '\\' {
				s.dispatch(handle)
			} else {
				if !s.drop && len(s.buf) < 128*1024 {
					s.buf = append(s.buf, 0x1b, b)
				}
				s.state = stateBody
			}
		}
	}
}

func (s *Scanner) dispatch(handle func(code int, payload string)) {
	if !s.drop && len(s.buf) > 0 {
		code, payload := 0, string(s.buf)
		if i := strings.IndexByte(payload, ';'); i >= 0 {
			code = atoi(payload[:i])
			payload = payload[i+1:]
		} else {
			code = atoi(payload)
			payload = ""
		}
		handle(code, payload)
	}
	s.state = stateIdle
	s.buf = s.buf[:0]
	s.drop = false
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
		if n > 1_000_000 {
			return 0
		}
	}
	return n
}
