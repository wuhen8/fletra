package term

import (
	"fmt"
	"image/color"
)

// RowSnapshot is one row of a screen snapshot.
type RowSnapshot struct {
	Cells   []Cell
	Wrapped bool
}

// Snapshot is an immutable copy of a screen's cells, for row diffs.
type Snapshot struct {
	W, H int
	Rows []RowSnapshot
	// Cursor and modes are captured by SnapshotActive and use by ScreenDiff.
	Cursor       cursorPos
	CursorHidden bool
	CursorStyle  int
	Reverse      bool
	Alt          bool
}

// RowDiff is one row that differs from a previous snapshot.
type RowDiff struct {
	Row     int
	Cells   []Cell
	Wrapped bool
}

// Snapshot copies the active screen. The copy shares no cells with the
// terminal, so it stays valid while output keeps arriving.
func (e *Emulator) SnapshotMain() Snapshot {
	if e == nil || e.main == nil {
		return Snapshot{}
	}
	return e.main.snapshot()
}

func (s *Screen) snapshot() Snapshot {
	snap := Snapshot{W: s.w, H: s.h, Rows: make([]RowSnapshot, s.h)}
	for y := 0; y < s.h; y++ {
		snap.Rows[y] = RowSnapshot{Cells: append([]Cell(nil), s.lines[y]...), Wrapped: s.wrapped[y]}
	}
	return snap
}

// DiffMain returns the rows that changed since prev, in screen order.
func (e *Emulator) DiffMain(prev Snapshot) []RowDiff {
	if e == nil || e.main == nil {
		return nil
	}
	return e.main.diff(prev)
}

func (s *Screen) diff(prev Snapshot) []RowDiff {
	if prev.W != s.w || prev.H != s.h || len(prev.Rows) != s.h {
		return nil
	}
	var out []RowDiff
	for y := 0; y < s.h; y++ {
		if rowsEqual(prev.Rows[y].Cells, s.lines[y]) && prev.Rows[y].Wrapped == s.wrapped[y] {
			continue
		}
		out = append(out, RowDiff{Row: y, Cells: append([]Cell(nil), s.lines[y]...), Wrapped: s.wrapped[y]})
	}
	return out
}

func rowsEqual(a, b []Cell) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !cellsEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

func colorsEqual(a, b color.Color) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}

func cellsEqual(a, b Cell) bool {
	if a.Content != b.Content || a.Width != b.Width || a.Style.Attrs != b.Style.Attrs ||
		a.Style.Underline != b.Style.Underline || a.Link != b.Link ||
		a.Image != b.Image || a.Placement != b.Placement || a.ImageCols != b.ImageCols || a.ImageRows != b.ImageRows ||
		a.ImageX != b.ImageX || a.ImageY != b.ImageY {
		return false
	}
	return colorsEqual(a.Style.Fg, b.Style.Fg) && colorsEqual(a.Style.Bg, b.Style.Bg)
}

// SnapshotActive copies the screen currently shown, including the alternate
// screen. ScreenDiff uses it to describe what a terminal would have to draw.
func (e *Emulator) SnapshotActive() Snapshot {
	if e == nil || e.scr == nil {
		return Snapshot{}
	}
	snap := e.scr.snapshot()
	snap.Cursor = e.scr.cur.pos()
	snap.CursorHidden = e.scr.cur.Hidden
	snap.CursorStyle = e.scr.cur.CursorStyle
	snap.Reverse = e.m.reverse
	snap.Alt = e.scr == e.alt
	return snap
}

// ScreenDiff returns the terminal byte stream that turns a terminal showing
// prev into one showing the active screen. It is the owner-side equivalent of
// Mosh's display diff: unchanged rows are skipped, changed rows are cleared and
// repainted, and the cursor and modes end in the current state.
func (e *Emulator) ScreenDiff(prev Snapshot) []byte {
	if e == nil || e.scr == nil {
		return nil
	}
	now := e.SnapshotActive()
	full := prev.W != now.W || prev.H != now.H || len(prev.Rows) != len(now.Rows)
	var out []byte
	if full {
		out = append(out, "\x1b[r\x1b[0m\x1b[H\x1b[2J"...)
	}
	for y := 0; y < now.H; y++ {
		changed := full || y >= len(prev.Rows) || prev.Rows[y].Wrapped != now.Rows[y].Wrapped ||
			!rowsEqual(prev.Rows[y].Cells, now.Rows[y].Cells)
		if !changed {
			continue
		}
		out = append(out, fmt.Sprintf("\x1b[%d;1H\x1b[0m\x1b[K", y+1)...)
		out = appendRowANSI(out, now.Rows[y].Cells, now.W)
	}
	if now.CursorHidden {
		out = append(out, "\x1b[?25l"...)
	} else {
		out = append(out, fmt.Sprintf("\x1b[?25h\x1b[%d;%dH", now.Cursor.Y+1, now.Cursor.X+1)...)
	}
	out = append(out, fmt.Sprintf("\x1b[%d q", now.CursorStyle)...)
	if now.Reverse {
		out = append(out, "\x1b[?5h"...)
	} else {
		out = append(out, "\x1b[?5l"...)
	}
	if now.Alt {
		out = append(out, "\x1b[?1049h"...)
	} else {
		out = append(out, "\x1b[?1049l"...)
	}
	return out
}

func appendRowANSI(out []byte, cells []Cell, width int) []byte {
	var last Style
	first := true
	for x := 0; x < width && x < len(cells); {
		c := cells[x]
		if c.Width == 0 {
			x++
			continue
		}
		if first || !styleEqual(last, c.Style) {
			out = appendSGR(out, c.Style)
			last, first = c.Style, false
		}
		if c.Content == "" {
			out = append(out, ' ')
		} else {
			out = append(out, c.Content...)
		}
		if c.Width > 1 {
			x += c.Width
		} else {
			x++
		}
	}
	return out
}

func styleEqual(a, b Style) bool {
	return a.Attrs == b.Attrs && a.Underline == b.Underline && colorsEqual(a.Fg, b.Fg) && colorsEqual(a.Bg, b.Bg)
}

func appendSGR(out []byte, s Style) []byte {
	out = append(out, "\x1b[0"...)
	if s.Attrs&AttrBold != 0 {
		out = append(out, ";1"...)
	}
	if s.Attrs&AttrDim != 0 {
		out = append(out, ";2"...)
	}
	if s.Attrs&AttrItalic != 0 {
		out = append(out, ";3"...)
	}
	if s.Attrs&AttrBlink != 0 {
		out = append(out, ";5"...)
	}
	if s.Attrs&AttrReverse != 0 {
		out = append(out, ";7"...)
	}
	if s.Attrs&AttrHidden != 0 {
		out = append(out, ";8"...)
	}
	if s.Attrs&AttrStrikethrough != 0 {
		out = append(out, ";9"...)
	}
	if s.Underline != 0 {
		out = append(out, ";4"...)
	}
	if c := s.Fg; c != nil {
		r, g, b, _ := c.RGBA()
		out = append(out, fmt.Sprintf(";38;2;%d;%d;%d", r>>8, g>>8, b>>8)...)
	}
	if c := s.Bg; c != nil {
		r, g, b, _ := c.RGBA()
		out = append(out, fmt.Sprintf(";48;2;%d;%d;%d", r>>8, g>>8, b>>8)...)
	}
	return append(out, 'm')
}
