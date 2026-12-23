package ansitext

import "strings"

// Clean strips PTY escape sequences and normalizes line endings for plain-text views.
func Clean(data []byte) string {
	s := string(data)
	// Strip the escape sequences a PTY emits; the console shows plain lines.
	s = StripOSC(s)
	s = StripCSI(s)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\x00", "")
	s = strings.ReplaceAll(s, "\x08", "")
	return s
}

// StripOSC removes OSC escape sequences terminated by BEL or ST.
func StripOSC(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == ']' {
			j := i + 2
			for j < len(s) {
				if s[j] == 0x07 {
					j++
					break
				}
				if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
					j += 2
					break
				}
				j++
			}
			i = j - 1
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// StripCSI removes CSI and two-byte escape sequences.
func StripCSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != 0x1b {
			b.WriteByte(s[i])
			continue
		}
		if i+1 >= len(s) {
			break
		}
		switch s[i+1] {
		case '[':
			j := i + 2
			for j < len(s) && s[j] >= 0x30 && s[j] <= 0x3f {
				j++
			}
			for j < len(s) && s[j] >= 0x20 && s[j] <= 0x2f {
				j++
			}
			if j < len(s) {
				j++
			}
			i = j - 1
		case ']':
			// handled by stripOSC
		default:
			// Two-byte escape, such as (B for a character set.
			if i+1 < len(s) {
				i++
			}
		}
	}
	return b.String()
}
