package term

import (
	"image/color"
	"strconv"
)

// applySGR applies a Select Graphic Rendition parameter string to the current
// pen. It accepts both semicolon and colon extended-color forms.
func (e *Emulator) applySGR(raw []byte) {
	s := &e.scr.cur.Style
	fields := splitSGR(string(raw))
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if f == "" {
			e.resetStyle()
			continue
		}
		parts := splitColon(f)
		code, _ := strconv.Atoi(parts[0])
		if len(parts) > 1 {
			switch code {
			case 4:
				v, _ := strconv.Atoi(parts[1])
				s.Underline = clamp(v, 0, 5)
			case 38, 48:
				c := e.colonColor(parts)
				if code == 38 {
					s.Fg = c
				} else {
					s.Bg = c
				}
			}
			continue
		}
		switch {
		case code == 0:
			e.resetStyle()
		case code == 1:
			s.Attrs |= AttrBold
		case code == 2:
			s.Attrs |= AttrDim
		case code == 3:
			s.Attrs |= AttrItalic
		case code == 4:
			s.Underline = 1
		case code == 5:
			s.Attrs |= AttrBlink
		case code == 7:
			s.Attrs |= AttrReverse
		case code == 8:
			s.Attrs |= AttrHidden
		case code == 9:
			s.Attrs |= AttrStrikethrough
		case code == 21:
			s.Underline = 2
		case code == 22:
			s.Attrs &^= AttrBold | AttrDim
		case code == 23:
			s.Attrs &^= AttrItalic
		case code == 24:
			s.Underline = 0
		case code == 25:
			s.Attrs &^= AttrBlink
		case code == 27:
			s.Attrs &^= AttrReverse
		case code == 28:
			s.Attrs &^= AttrHidden
		case code == 29:
			s.Attrs &^= AttrStrikethrough
		case code >= 30 && code <= 37:
			s.Fg = e.colorIndex(code - 30)
		case code == 38 || code == 48:
			c, used := e.semicolonColor(fields[i+1:])
			if c != nil {
				if code == 38 {
					s.Fg = c
				} else {
					s.Bg = c
				}
			}
			i += used
		case code == 39:
			s.Fg = nil
		case code >= 40 && code <= 47:
			s.Bg = e.colorIndex(code - 40)
		case code == 49:
			s.Bg = nil
		case code == 58:
			// Underline color is accepted and discarded.
			_, used := e.semicolonColor(fields[i+1:])
			i += used
		case code == 59:
		case code >= 90 && code <= 97:
			s.Fg = e.colorIndex(code - 90 + 8)
		case code >= 100 && code <= 107:
			s.Bg = e.colorIndex(code - 100 + 8)
		}
	}
}

func (e *Emulator) resetStyle() {
	e.scr.cur.Style = Style{}
}

func splitSGR(raw string) []string {
	out := make([]string, 0, 8)
	start := 0
	for i := 0; i < len(raw); i++ {
		if raw[i] == ';' {
			out = append(out, raw[start:i])
			start = i + 1
		}
	}
	out = append(out, raw[start:])
	return out
}

func splitColon(s string) []string {
	out := make([]string, 0, 4)
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == ':' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	out = append(out, s[start:])
	return out
}

// semicolonColor parses 5;n, 2;r;g;b and returns how many fields it consumed.
func (e *Emulator) semicolonColor(fields []string) (c color.Color, used int) {
	if len(fields) == 0 {
		return nil, 0
	}
	mode, _ := strconv.Atoi(fields[0])
	switch mode {
	case 5:
		if len(fields) < 2 {
			return nil, len(fields)
		}
		n, _ := strconv.Atoi(fields[1])
		return e.colorIndex(n), 2
	case 2:
		if len(fields) < 4 {
			return nil, len(fields)
		}
		r, _ := strconv.Atoi(fields[1])
		g, _ := strconv.Atoi(fields[2])
		b, _ := strconv.Atoi(fields[3])
		return rgbColor(r, g, b), 4
	}
	return nil, 1
}

func (e *Emulator) colonColor(parts []string) color.Color {
	if len(parts) < 2 {
		return nil
	}
	mode, _ := strconv.Atoi(parts[1])
	switch mode {
	case 5:
		if len(parts) >= 3 {
			n, _ := strconv.Atoi(parts[2])
			return e.colorIndex(n)
		}
	case 2:
		// 38:2::r:g:b or 38:2:r:g:b
		values := parts[2:]
		if len(values) >= 4 && values[0] == "" {
			values = values[1:]
		}
		if len(values) >= 3 {
			r, _ := strconv.Atoi(values[0])
			g, _ := strconv.Atoi(values[1])
			b, _ := strconv.Atoi(values[2])
			return rgbColor(r, g, b)
		}
	}
	return nil
}
