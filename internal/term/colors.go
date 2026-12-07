package term

import (
	"image/color"
	"strconv"
	"strings"
)

// SetDefaultColors tells the emulator the theme's default foreground,
// background and cursor colors, so it can answer OSC 10/11/12 queries.
func (e *Emulator) SetDefaultColors(fg, bg, cursor color.RGBA) {
	e.defFG, e.defBG, e.defCursor = fg, bg, cursor
	e.hasDefaults = true
}

// handleOSCPalette handles OSC 4 and OSC 104: palette set/query/reset.
func (e *Emulator) handleOSCPalette(rest string) {
	if rest == "" {
		return
	}
	fields := strings.Split(rest, ";")
	for i := 0; i+1 < len(fields); i += 2 {
		n, err := strconv.Atoi(fields[i])
		if err != nil || n < 0 || n > 255 {
			continue
		}
		spec := fields[i+1]
		if spec == "?" {
			c := e.paletteAt(n)
			e.reply("\x1b]4;" + strconv.Itoa(n) + ";" + xcolorString(c) + "\x1b\\")
			continue
		}
		if c, ok := parseXColor(spec); ok {
			if !e.paletteInit {
				e.palette = basicColors
				e.paletteInit = true
			}
			e.palette[n] = c
		}
	}
}

// handleOSCResetPalette handles OSC 104: reset one or all palette entries.
func (e *Emulator) handleOSCResetPalette(rest string) {
	if !e.paletteInit {
		e.palette = basicColors
		e.paletteInit = true
	}
	if rest == "" {
		e.palette = basicColors
		return
	}
	for _, field := range strings.Split(rest, ";") {
		n, err := strconv.Atoi(field)
		if err == nil && n >= 0 && n <= 255 {
			e.palette[n] = basicColors[n]
		}
	}
}

// handleOSCDefaultColor handles OSC 10 (foreground), 11 (background) and 12
// (cursor). A "?" asks for the current value; an RGB spec sets it.
func (e *Emulator) handleOSCDefaultColor(which int, rest string) {
	if rest == "" {
		return
	}
	var cur color.RGBA
	switch which {
	case 10:
		cur = e.defFG
	case 11:
		cur = e.defBG
	case 12:
		cur = e.defCursor
	}
	if !e.hasDefaults {
		cur = defaultXColor(which)
	}
	fields := strings.Split(rest, ";")
	for _, field := range fields {
		if field == "?" {
			e.reply("\x1b]" + strconv.Itoa(which) + ";" + xcolorString(cur) + "\x1b\\")
			continue
		}
		if c, ok := parseXColor(field); ok {
			switch which {
			case 10:
				e.defFG = c
			case 11:
				e.defBG = c
			case 12:
				e.defCursor = c
			}
			e.hasDefaults = true
			cur = c
		}
	}
}

func defaultXColor(which int) color.RGBA {
	switch which {
	case 11:
		return color.RGBA{0, 0, 0, 0xff}
	case 12:
		return color.RGBA{0xd0, 0xd0, 0xd0, 0xff}
	default:
		return color.RGBA{0xd0, 0xd0, 0xd0, 0xff}
	}
}

func (e *Emulator) paletteAt(n int) color.RGBA {
	if !e.paletteInit {
		return basicColors[n]
	}
	return e.palette[n]
}

func xcolorString(c color.RGBA) string {
	const hex = "0123456789abcdef"
	b := []byte("rgb:0000/0000/0000")
	for i, v := range []uint8{c.R, c.G, c.B} {
		off := 4 + i*5
		b[off] = hex[v>>4]
		b[off+1] = hex[v&0xf]
		b[off+2] = hex[v>>4]
		b[off+3] = hex[v&0xf]
	}
	return string(b)
}

func parseXColor(s string) (color.RGBA, bool) {
	if strings.HasPrefix(s, "#") {
		h := s[1:]
		if len(h) == 3 {
			r, ok1 := hexByte(strings.Repeat(string(h[0]), 2))
			g, ok2 := hexByte(strings.Repeat(string(h[1]), 2))
			b, ok3 := hexByte(strings.Repeat(string(h[2]), 2))
			return color.RGBA{r, g, b, 0xff}, ok1 && ok2 && ok3
		}
		if len(h) == 6 {
			r, ok1 := hexByte(h[0:2])
			g, ok2 := hexByte(h[2:4])
			b, ok3 := hexByte(h[4:6])
			return color.RGBA{r, g, b, 0xff}, ok1 && ok2 && ok3
		}
		return color.RGBA{}, false
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "rgb:") {
		parts := strings.Split(s[4:], "/")
		if len(parts) != 3 {
			return color.RGBA{}, false
		}
		var out [3]uint8
		for i, p := range parts {
			v, ok := scaleHex(p)
			if !ok {
				return color.RGBA{}, false
			}
			out[i] = v
		}
		return color.RGBA{out[0], out[1], out[2], 0xff}, true
	}
	return color.RGBA{}, false
}

func scaleHex(p string) (uint8, bool) {
	if len(p) < 1 || len(p) > 4 {
		return 0, false
	}
	v, err := strconv.ParseUint(p, 16, 16)
	if err != nil {
		return 0, false
	}
	switch len(p) {
	case 1:
		return uint8(v * 0x11), true
	case 2:
		return uint8(v), true
	case 3:
		return uint8(v >> 4), true
	default:
		return uint8(v >> 8), true
	}
}

func hexByte(s string) (uint8, bool) {
	v, err := strconv.ParseUint(s, 16, 8)
	return uint8(v), err == nil
}
