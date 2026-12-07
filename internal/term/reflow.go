package term

import "sort"

type srcRow struct {
	cells   []Cell
	wrapped bool
	id      uint64
}

type reflowState struct {
	width int
	rows  [][]Cell
	wrap  []bool
	ids   []uint64
	// buf hands out row slabs in batches: a full 50k-line history would
	// otherwise allocate one slice per row and spend its time in the GC.
	buf   []Cell
	bufAt int
}

func (r *reflowState) newLine() []Cell {
	if r.bufAt+r.width > len(r.buf) {
		n := 512
		if n*r.width < 32<<10 {
			n = (32 << 10) / max(r.width, 1)
		}
		r.buf = make([]Cell, max(n, 1)*r.width)
		r.bufAt = 0
	}
	line := r.buf[r.bufAt : r.bufAt+r.width : r.bufAt+r.width]
	r.bufAt += r.width
	return line
}

func (r *reflowState) newCells(n int) []Cell {
	if n < 1 {
		return nil
	}
	if r.bufAt+n > len(r.buf) {
		size := max(32<<10, n)
		r.buf = make([]Cell, size)
		r.bufAt = 0
	}
	line := r.buf[r.bufAt : r.bufAt+n : r.bufAt+n]
	r.bufAt += n
	return line
}

func makeLine(width int) []Cell {
	// The zero Cell is a blank single-width cell; avoid touching every slot
	// when a large history is rewrapped.
	return make([]Cell, width)
}

func cellAt(line []Cell, x int) Cell {
	if x >= 0 && x < len(line) {
		return line[x]
	}
	return EmptyCell
}

func usedWidth(line []Cell, width int, intermediate bool) int {
	if intermediate {
		return width
	}
	for i := len(line) - 1; i >= 0; i-- {
		c := &line[i]
		if !c.IsBlank() {
			w := c.Width
			if w <= 0 {
				w = 1
			}
			if i+w > width {
				return width
			}
			return i + w
		}
	}
	return 0
}

func padLine(line []Cell, width int) []Cell {
	if len(line) >= width {
		return line[:width]
	}
	out := makeLine(width)
	copy(out, line)
	return out
}

func trimLine(line []Cell) []Cell {
	return line[:usedWidth(line, len(line), false)]
}

// emitLogical appends one logical line, made of consecutive source rows, at
// the target width. starts and bases record where each source row lands so the
// cursor and owner anchors can be mapped with the same coordinates.
func (r *reflowState) emitLogical(rows []srcRow, oldW int, starts, bases []int, first int) {
	// The overwhelmingly common case is one logical line that fits the new
	// width. Copying the used cells is much cheaper than walking them and
	// re-testing wide/zero-width cases for every resize.
	if len(rows) == 1 && !rows[0].wrapped {
		used := usedWidth(rows[0].cells, oldW, false)
		if used <= r.width {
			// A wide glyph at the end of a trimmed history row has no
			// placeholder cell: usedWidth counts both columns, while the
			// slice only holds the glyph. Pad that last column instead of
			// slicing past the row's capacity.
			line := rows[0].cells
			if used <= len(line) {
				line = line[:used]
			} else {
				padded := make([]Cell, used)
				copy(padded, line)
				line = padded
			}
			starts[first] = len(r.rows)
			bases[first] = 0
			id := rows[0].id
			if id == 0 {
				id = nextLineID()
			}
			r.rows = append(r.rows, line)
			r.wrap = append(r.wrap, false)
			r.ids = append(r.ids, id)
			return
		}
	}
	line := r.newLine()
	x := 0
	base := 0
	pendingID := uint64(0)
	appendRow := func(wrap bool) {
		r.rows = append(r.rows, line)
		r.wrap = append(r.wrap, wrap)
		if pendingID == 0 {
			pendingID = nextLineID()
		}
		r.ids = append(r.ids, pendingID)
		pendingID = 0
		line = r.newLine()
		x = 0
	}
	for k := range rows {
		idx := first + k
		starts[idx] = len(r.rows)
		bases[idx] = base
		if pendingID == 0 {
			pendingID = rows[k].id
		}

		used := usedWidth(rows[k].cells, oldW, false)
		for i := 0; i < used; {
			c := cellAt(rows[k].cells, i)
			step := c.Width
			if step <= 0 {
				step = 1
			}
			if c.Width <= 0 && c.Content == "" {
				if i > 0 && cellAt(rows[k].cells, i-1).Width > 1 {
					i++
					continue
				}
				c = EmptyCell
			}
			cw := c.Width
			if cw <= 0 {
				cw = 1
			}
			if cw > r.width {
				cw = 1
				c.Width = 1
			}
			if x+cw > r.width {
				appendRow(true)
			}
			line[x] = c
			if cw == 2 && x+1 < r.width {
				line[x+1] = Cell{}
			}
			x += cw
			i += step
		}
		base += used
	}
	appendRow(false)
}

// reflowAnchorRow maps an old absolute buffer line to its new absolute line.
// oldBase is the offset in the logical line where the old row starts; an old
// column x is oldBase+x cells into the logical line.
type reflowAnchorRow struct {
	oldAbs  int
	oldBase int
	newAbs  int
	valid   bool
}

// MapAnchor maps an absolute buffer position across the last main-screen
// reflow. It returns false when the row was not part of the reflow or was
// dropped by the history budget.
func (s *Screen) MapAnchor(line, x int) (int, int, bool) {
	if s == nil || len(s.anchorMap) == 0 {
		return 0, 0, false
	}
	i := sort.Search(len(s.anchorMap), func(i int) bool { return s.anchorMap[i].oldAbs >= line })
	if i >= len(s.anchorMap) || s.anchorMap[i].oldAbs != line || !s.anchorMap[i].valid {
		return 0, 0, false
	}
	a := s.anchorMap[i]
	offset := a.oldBase + max(x, 0)
	newLine := a.newAbs + offset/max(s.w, 1)
	newX := offset % max(s.w, 1)
	return newLine, newX, true
}

// resizeReflow rebuilds all history and screen content at the new width,
// keeping the cursor at the same logical cell and recording a map for the
// owner's selection, prompt marks and search hits.
func (s *Screen) resizeReflow(width, height int) {
	oldW, oldH := s.w, s.h
	oldPos := s.cur.pos()
	oldSaved := s.saved.pos()

	var src []srcRow
	if s.sb != nil {
		n := s.sb.len()
		src = make([]srcRow, 0, n+oldH)
		for i := 0; i < n; i++ {
			src = append(src, srcRow{cells: s.sb.line(i), wrapped: s.sb.wrappedAt(i), id: s.sb.idAt(i)})
		}
	}
	histLen := len(src)

	lastContent := s.cur.Y
	for y := 0; y < oldH; y++ {
		if y >= len(s.wrapped) || !s.wrapped[y] {
			if used := usedWidth(s.lines[y], oldW, false); used > 0 {
				lastContent = max(lastContent, y)
			}
		} else {
			lastContent = max(lastContent, y)
		}
	}
	visH := min(oldH, lastContent+1)
	for y := 0; y < visH; y++ {
		wrap := y < len(s.wrapped) && s.wrapped[y]
		src = append(src, srcRow{cells: s.lines[y], wrapped: wrap, id: s.ids[y]})
	}

	starts := make([]int, len(src))
	bases := make([]int, len(src))
	rf := &reflowState{width: width, rows: make([][]Cell, 0, len(src)+len(src)/width+1), wrap: make([]bool, 0, len(src)+1), ids: make([]uint64, 0, len(src)+1)}
	for i := 0; i < len(src); {
		j := i
		for j < len(src)-1 && src[j].wrapped {
			j++
		}
		rf.emitLogical(src[i:j+1], oldW, starts, bases, i)
		i = j + 1
	}

	curRow, curCol := 0, 0
	if idx := histLen + s.cur.Y; idx >= 0 && idx < len(starts) {
		offset := bases[idx] + max(s.cur.X, 0)
		curRow = starts[idx] + offset/width
		curCol = offset % width
	}
	if curRow >= len(rf.rows) {
		curRow = len(rf.rows) - 1
		curCol = width - 1
	}

	keepRow := oldPos.Y
	if keepRow >= height {
		keepRow = height - 1
	}
	start := curRow - keepRow
	if start < 0 {
		start = 0
	}
	maxStart := len(rf.rows) - height
	if maxStart < 0 {
		maxStart = 0
	}
	if start > maxStart {
		start = maxStart
	}
	if start >= len(rf.rows) {
		start = len(rf.rows) - 1
	}
	if start < 0 {
		start = 0
	}

	hist := rf.rows[:start]
	histWrap := rf.wrap[:start]
	histIDs := rf.ids[:start]
	for i := range hist {
		if !histWrap[i] {
			hist[i] = trimLine(hist[i])
		}
	}
	dropPrefix := 0
	if s.sb != nil {
		lines := make([][]Cell, 0, len(hist))
		wraps := make([]bool, 0, len(hist))
		widths := make([]int, 0, len(hist))
		ids := make([]uint64, 0, len(hist))
		lines = append(lines, hist...)
		wraps = append(wraps, histWrap...)
		ids = append(ids, histIDs...)
		for range hist {
			widths = append(widths, width)
		}
		s.sb.setMixedIDs(lines, wraps, widths, ids)
		dropPrefix = len(hist) - s.sb.len()
	}

	screen := make([][]Cell, 0, height)
	screenWrap := make([]bool, 0, height)
	screenIDs := make([]uint64, 0, height)
	for y := 0; y < height; y++ {
		if k := start + y; k < len(rf.rows) {
			screen = append(screen, padLine(rf.rows[k], width))
			screenWrap = append(screenWrap, rf.wrap[k])
			screenIDs = append(screenIDs, rf.ids[k])
		} else {
			screen = append(screen, makeLine(width))
			screenWrap = append(screenWrap, false)
			screenIDs = append(screenIDs, nextLineID())
		}
	}

	s.w, s.h = width, height
	s.lines = screen
	s.wrapped = screenWrap
	s.ids = screenIDs
	s.tabs = resizeTabs(s.tabs, width)
	s.scrollTop, s.scrollBottom = 0, height

	newY := curRow - start
	if newY < 0 {
		newY = 0
	}
	if newY >= height {
		newY = height - 1
	}
	if curCol < 0 {
		curCol = 0
	}
	if curCol >= width {
		curCol = width - 1
	}
	s.cur.X, s.cur.Y = curCol, newY
	s.cur.pendingWrap = false
	s.lastX, s.lastY = -1, -1

	if oldSaved.Y >= 0 && oldSaved.Y < visH {
		if idx := histLen + oldSaved.Y; idx >= 0 && idx < len(starts) {
			offset := bases[idx] + max(oldSaved.X, 0)
			row := starts[idx] + offset/width - start
			col := offset % width
			if row < 0 {
				row = 0
			}
			if row >= height {
				row = height - 1
			}
			if col >= width {
				col = width - 1
			}
			s.saved.X, s.saved.Y = col, row
			s.saved.pendingWrap = false
		}
	}

	// Build the owner-visible anchor map after history trimming. newAbs is
	// the row index in the new buffer: history rows first, then the screen.
	s.anchorMap = s.anchorMap[:0]
	for k := 0; k < len(src); k++ {
		newAbs := starts[k] - dropPrefix
		valid := newAbs >= 0
		s.anchorMap = append(s.anchorMap, reflowAnchorRow{
			oldAbs:  k,
			oldBase: bases[k],
			newAbs:  newAbs,
			valid:   valid,
		})
	}
}
