package term

import "sync/atomic"

// lineIDSeq numbers retained lines. An inline image anchors to the line it
// was printed on, so scrolling and reflow move the picture with its text
// instead of pinning it to a row.
var lineIDSeq atomic.Uint64

func nextLineID() uint64 { return lineIDSeq.Add(1) }

// cursorPos is a plain screen coordinate.
type cursorPos struct {
	X, Y int
}

// Cursor is the terminal cursor and its pen.
type Cursor struct {
	X, Y        int
	Hidden      bool
	Style       Style
	Charset     int // 0 = ASCII, 1 = DEC special graphics
	CursorStyle int // 0 = owner default; DECSCUSR 1..6
	pendingWrap bool
}

func (c *Cursor) pos() cursorPos { return cursorPos{X: c.X, Y: c.Y} }

// Screen is one terminal screen: the main screen or the alternate screen.
type Screen struct {
	w, h    int
	lines   [][]Cell
	wrapped []bool
	ids     []uint64
	owner   *Emulator

	cur, saved   Cursor
	scrollTop    int
	scrollBottom int

	sb     *Scrollback
	alt    bool
	reflow bool
	m      *modes

	lastX, lastY int
	lastRune     rune
	joinNext     bool
	tabs         []bool
	anchorMap    []reflowAnchorRow
	kittyFlags   int
	kittyStack   []int
}

func newScreen(w, h int, m *modes, alt bool, sb *Scrollback, reflow bool) *Screen {
	s := &Screen{
		w: w, h: h, m: m, alt: alt, sb: sb, reflow: reflow,
		scrollTop: 0, scrollBottom: h,
	}
	s.lines = make([][]Cell, h)
	s.ids = make([]uint64, h)
	for i := range s.lines {
		s.lines[i] = makeLine(w)
		s.ids[i] = nextLineID()
	}
	s.wrapped = make([]bool, h)
	s.tabs = defaultTabs(w)
	return s
}

func (s *Screen) width() int  { return s.w }
func (s *Screen) height() int { return s.h }

func (s *Screen) cellAt(x, y int) *Cell {
	if x < 0 || x >= s.w || y < 0 || y >= s.h {
		return nil
	}
	return &s.lines[y][x]
}

func (s *Screen) blank() Cell {
	c := EmptyCell
	c.Style.Bg = s.cur.Style.Bg
	return c
}

func (s *Screen) fillLine(y, from, to int) {
	if y < 0 || y >= s.h {
		return
	}
	if from < 0 {
		from = 0
	}
	if to > s.w {
		to = s.w
	}
	s.dropImagesIn(y, from, to)
	b := s.blank()
	for x := from; x < to; x++ {
		s.lines[y][x] = b
	}
	sanitizeLine(s.lines[y])
	if from == 0 && to == s.w {
		s.wrapped[y] = false
		if y > 0 {
			s.wrapped[y-1] = false
		}
	}
}

func (s *Screen) clear() {
	if s.owner != nil {
		for _, id := range s.ids {
			s.owner.dropPlacementsOnLine(id)
		}
	}
	for y := 0; y < s.h; y++ {
		s.lines[y] = makeLine(s.w)
		s.wrapped[y] = false
		s.ids[y] = nextLineID()
	}
	s.lastX, s.lastY = -1, -1
	s.lastRune = 0
	s.joinNext = false
}

// clearWithScrollback saves the visible non-empty rows to history before
// clearing, matching xterm's ED 2 behavior.
func (s *Screen) clearWithScrollback() {
	if s.sb != nil && !s.alt {
		for y := 0; y < s.h; y++ {
			if !lineEmpty(s.lines[y]) || (y < len(s.wrapped) && s.wrapped[y]) {
				s.sb.pushID(s.lines[y], s.wrapped[y], s.w, s.ids[y])
			}
		}
		// The screen gets fresh identities; the old ones now belong to the
		// history clones, so clearing the screen must not delete their images.
		for y := 0; y < s.h; y++ {
			s.ids[y] = nextLineID()
		}
	}
	s.clear()
}

func lineEmpty(line []Cell) bool {
	for i := range line {
		if !line[i].IsBlank() {
			return false
		}
	}
	return true
}

func (s *Screen) writeRune(r rune, style Style, link Link) {
	if s.cur.Charset == 1 {
		if m, ok := decSpecial[r]; ok {
			r = m
		}
	}
	if isCombining(r) || r == 0x200d || s.joinNext {
		if r == 0x200d {
			s.joinNext = true
		} else {
			s.joinNext = false
		}
		s.appendLast(string(r))
		return
	}
	if isRegionalIndicator(r) {
		if last := s.adjacentLast(); last != nil && last.Width == 2 && len(last.Content) > 0 && isRegionalIndicator([]rune(last.Content)[0]) {
			last.Content += string(r)
			return
		}
	}
	w := runeWidth(r)
	if w <= 0 {
		s.appendLast(string(r))
		return
	}
	s.printCell(Cell{Content: string(r), Width: w, Style: style, Link: link})
}

// adjacentLast returns the cell immediately before the cursor, but only when
// the cursor has not moved since that cell was printed. Combining marks and
// ZWJ sequences must not attach to stale cells after a newline or cursor jump.
func (s *Screen) adjacentLast() *Cell {
	if s.lastX < 0 || s.lastX >= s.w || s.lastY < 0 || s.lastY >= s.h {
		return nil
	}
	last := &s.lines[s.lastY][s.lastX]
	w := last.Width
	if w <= 0 {
		w = 1
	}
	if s.cur.Y != s.lastY {
		return nil
	}
	if s.cur.pendingWrap {
		if s.lastX+w < s.w {
			return nil
		}
	} else if s.cur.X != s.lastX+w {
		return nil
	}
	return last
}

func (s *Screen) appendLast(text string) {
	if text == "" {
		return
	}
	if last := s.adjacentLast(); last != nil {
		last.Content += text
	}
}

// clearWide clears the whole character occupying x, including the second
// column of a wide character and the first column when x is a placeholder.
func clearWide(line []Cell, x int, blank Cell) {
	if x < 0 || x >= len(line) {
		return
	}
	c := line[x]
	if c.Width == 0 {
		line[x] = blank
		if x > 0 && line[x-1].Width > 1 {
			line[x-1] = blank
		}
		return
	}
	line[x] = blank
	if c.Width > 1 && x+1 < len(line) {
		line[x+1] = blank
	}
}

// sanitizeLine removes orphan wide-character cells left by partial erases or
// inserts, so the renderer never draws half a glyph.
func sanitizeLine(line []Cell) {
	for x := 0; x < len(line); {
		switch {
		case line[x].Width > 1:
			if x+1 < len(line) && line[x+1].Width == 0 {
				x += 2
				continue
			}
			line[x] = EmptyCell
			x++
		case line[x].Width == 0:
			if x > 0 && line[x-1].Width > 1 {
				x++
				continue
			}
			line[x] = EmptyCell
			x++
		default:
			x++
		}
	}
}

func (s *Screen) printCell(c Cell) {
	if c.Width <= 0 {
		c.Width = 1
	}
	if s.m.autowrap && s.cur.pendingWrap {
		s.markWrapped(s.cur.Y)
		s.index()
		s.cur.X = 0
		s.cur.pendingWrap = false
	}
	if c.Width > s.w {
		c.Width = 1
	}
	if c.Width == 2 && s.cur.X >= s.w-1 {
		if s.m.autowrap {
			s.markWrapped(s.cur.Y)
			s.index()
			s.cur.X = 0
		} else {
			c.Width = 1
		}
	}
	if s.m.insert {
		s.insertCells(c.Width)
	}
	if s.cur.Y >= 0 && s.cur.Y < s.h && s.cur.X >= 0 && s.cur.X < s.w {
		s.dropImagesIn(s.cur.Y, s.cur.X, min(s.cur.X+c.Width, s.w))
		line := s.lines[s.cur.Y]
		b := s.blank()
		clearWide(line, s.cur.X, b)
		if c.Width == 2 && s.cur.X+1 < s.w {
			clearWide(line, s.cur.X+1, b)
		}
		line[s.cur.X] = c
		for _, r := range c.Content {
			s.lastRune = r
			break
		}
		if c.Width == 2 && s.cur.X+1 < s.w {
			line[s.cur.X+1] = Cell{Width: 0, Style: c.Style, Link: c.Link}
		}
		s.lastX, s.lastY = s.cur.X, s.cur.Y
	}
	if s.cur.X+c.Width >= s.w {
		s.cur.X = s.w - 1
		s.cur.pendingWrap = s.m.autowrap
	} else {
		s.cur.X += c.Width
	}
}

func (s *Screen) alignmentPattern() {
	style := s.cur.Style
	for y := 0; y < s.h; y++ {
		for x := 0; x < s.w; x++ {
			s.lines[y][x] = Cell{Content: "E", Width: 1, Style: style}
		}
		s.wrapped[y] = false
	}
	s.scrollTop, s.scrollBottom = 0, s.h
	s.cur.X, s.cur.Y = 0, 0
	s.cur.pendingWrap = false
	s.lastX, s.lastY = -1, -1
	s.lastRune = 'E'
}

// dropImagesIn removes any image placement that intersects a range being
// overwritten, so a later text write does not leave a ghost of the picture.
func (s *Screen) dropImagesIn(y, from, to int) {
	if s.owner == nil || y < 0 || y >= s.h {
		return
	}
	s.owner.dropPlacementsInRow(s.ids[y], max(from, 0), min(to, s.w))
}

func (s *Screen) carriageReturn() {
	s.cur.X = 0
	s.cur.pendingWrap = false
}

func (s *Screen) backspace() {
	if s.cur.pendingWrap {
		s.cur.pendingWrap = false
		return
	}
	if s.cur.X > 0 {
		s.cur.X--
	}
}

func defaultTabs(w int) []bool {
	t := make([]bool, max(w, 1))
	for x := 8; x < len(t); x += 8 {
		t[x] = true
	}
	return t
}

func (s *Screen) tab() {
	s.cur.pendingWrap = false
	for x := s.cur.X + 1; x < s.w; x++ {
		if x < len(s.tabs) && s.tabs[x] {
			s.cur.X = x
			return
		}
	}
	if s.w > 0 {
		s.cur.X = s.w - 1
	}
}

func (s *Screen) backTab() {
	s.cur.pendingWrap = false
	for x := s.cur.X - 1; x >= 0; x-- {
		if x < len(s.tabs) && s.tabs[x] {
			s.cur.X = x
			return
		}
	}
	s.cur.X = 0
}

func (s *Screen) setTab() {
	if s.cur.X >= 0 && s.cur.X < len(s.tabs) {
		s.tabs[s.cur.X] = true
	}
}

func (s *Screen) clearTabs(all bool) {
	for i := range s.tabs {
		if all || i == s.cur.X {
			s.tabs[i] = false
		}
	}
}

func (s *Screen) index() {
	if s.cur.Y >= s.scrollTop && s.cur.Y < s.scrollBottom && s.cur.Y == s.scrollBottom-1 {
		s.scrollUp(1)
	} else if s.cur.Y < s.h-1 {
		s.cur.Y++
	}
	s.cur.pendingWrap = false
}

func (s *Screen) reverseIndex() {
	if s.cur.Y >= s.scrollTop && s.cur.Y < s.scrollBottom && s.cur.Y == s.scrollTop {
		s.scrollDown(1)
	} else if s.cur.Y > 0 {
		s.cur.Y--
	}
	s.cur.pendingWrap = false
}

func (s *Screen) moveTo(x, y int, origin bool) {
	if origin {
		y += s.scrollTop
		y = clamp(y, s.scrollTop, s.scrollBottom-1)
	} else {
		y = clamp(y, 0, s.h-1)
	}
	s.cur.X = clamp(x, 0, s.w-1)
	s.cur.Y = y
	s.cur.pendingWrap = false
}

func (s *Screen) moveBy(dx, dy int) {
	s.cur.X = clamp(s.cur.X+dx, 0, s.w-1)
	lo, hi := 0, s.h-1
	if s.cur.Y >= s.scrollTop && s.cur.Y < s.scrollBottom {
		lo, hi = s.scrollTop, s.scrollBottom-1
	}
	s.cur.Y = clamp(s.cur.Y+dy, lo, hi)
	s.cur.pendingWrap = false
}

func (s *Screen) scrollUp(n int) {
	if n <= 0 || s.h == 0 {
		return
	}
	if n > s.scrollBottom-s.scrollTop {
		n = s.scrollBottom - s.scrollTop
	}
	for i := 0; i < n; i++ {
		if s.sb != nil && !s.alt && s.scrollTop == 0 && s.scrollBottom == s.h {
			s.sb.pushID(s.lines[0], s.wrapped[0], s.w, s.ids[0])
		}
		copy(s.lines[s.scrollTop:s.scrollBottom-1], s.lines[s.scrollTop+1:s.scrollBottom])
		copy(s.wrapped[s.scrollTop:s.scrollBottom-1], s.wrapped[s.scrollTop+1:s.scrollBottom])
		copy(s.ids[s.scrollTop:s.scrollBottom-1], s.ids[s.scrollTop+1:s.scrollBottom])
		s.lines[s.scrollBottom-1] = makeLine(s.w)
		s.wrapped[s.scrollBottom-1] = false
		s.ids[s.scrollBottom-1] = nextLineID()
	}
	s.lastX, s.lastY = -1, -1
}

func (s *Screen) scrollDown(n int) {
	if n <= 0 || s.h == 0 {
		return
	}
	if n > s.scrollBottom-s.scrollTop {
		n = s.scrollBottom - s.scrollTop
	}
	copy(s.lines[s.scrollTop+n:s.scrollBottom], s.lines[s.scrollTop:s.scrollBottom-n])
	copy(s.wrapped[s.scrollTop+n:s.scrollBottom], s.wrapped[s.scrollTop:s.scrollBottom-n])
	copy(s.ids[s.scrollTop+n:s.scrollBottom], s.ids[s.scrollTop:s.scrollBottom-n])
	for y := s.scrollTop; y < s.scrollTop+n; y++ {
		s.lines[y] = makeLine(s.w)
		s.wrapped[y] = false
		s.ids[y] = nextLineID()
	}
	s.lastX, s.lastY = -1, -1
}

func (s *Screen) eraseInDisplay(mode int) {
	x, y := s.cur.X, s.cur.Y
	switch mode {
	case 0:
		s.fillLine(y, x, s.w)
		for yy := y + 1; yy < s.h; yy++ {
			s.fillLine(yy, 0, s.w)
		}
	case 1:
		for yy := 0; yy < y; yy++ {
			s.fillLine(yy, 0, s.w)
		}
		s.fillLine(y, 0, x+1)
	case 2:
		s.clearWithScrollback()
	case 3:
		if s.owner != nil {
			s.owner.clearImages()
		}
		s.clear()
		if s.sb != nil {
			s.sb.clear()
		}
	}
	s.cur.pendingWrap = false
}

func (s *Screen) eraseInLine(mode int) {
	x := s.cur.X
	switch mode {
	case 0:
		s.fillLine(s.cur.Y, x, s.w)
	case 1:
		s.fillLine(s.cur.Y, 0, x+1)
	case 2:
		s.fillLine(s.cur.Y, 0, s.w)
	}
	s.cur.pendingWrap = false
}

func (s *Screen) eraseChars(n int) {
	if n <= 0 {
		n = 1
	}
	s.fillLine(s.cur.Y, s.cur.X, min(s.cur.X+n, s.w))
	s.cur.pendingWrap = false
}

func (s *Screen) insertCells(n int) {
	if n <= 0 || s.cur.X >= s.w {
		return
	}
	line := s.lines[s.cur.Y]
	n = min(n, s.w-s.cur.X)
	copy(line[s.cur.X+n:], line[s.cur.X:s.w-n])
	b := s.blank()
	for i := 0; i < n; i++ {
		line[s.cur.X+i] = b
	}
	sanitizeLine(line)
}

func (s *Screen) deleteCells(n int) {
	if n <= 0 || s.cur.X >= s.w {
		return
	}
	line := s.lines[s.cur.Y]
	n = min(n, s.w-s.cur.X)
	copy(line[s.cur.X:], line[s.cur.X+n:])
	b := s.blank()
	for i := s.w - n; i < s.w; i++ {
		line[i] = b
	}
	sanitizeLine(line)
}

func (s *Screen) insertLines(n int) {
	if n <= 0 || s.cur.Y < s.scrollTop || s.cur.Y >= s.scrollBottom {
		return
	}
	top := s.cur.Y
	bottom := s.scrollBottom
	n = min(n, bottom-top)
	copy(s.lines[top+n:bottom], s.lines[top:bottom-n])
	copy(s.wrapped[top+n:bottom], s.wrapped[top:bottom-n])
	copy(s.ids[top+n:bottom], s.ids[top:bottom-n])
	for y := top; y < top+n; y++ {
		s.lines[y] = makeLine(s.w)
		s.wrapped[y] = false
		s.ids[y] = nextLineID()
	}
	s.cur.X = 0
	s.cur.pendingWrap = false
}

func (s *Screen) deleteLines(n int) {
	if n <= 0 || s.cur.Y < s.scrollTop || s.cur.Y >= s.scrollBottom {
		return
	}
	top := s.cur.Y
	bottom := s.scrollBottom
	n = min(n, bottom-top)
	pushedToHistory := s.sb != nil && !s.alt && top == 0 && bottom == s.h
	if pushedToHistory {
		for i := 0; i < n; i++ {
			s.sb.pushID(s.lines[i], s.wrapped[i], s.w, s.ids[i])
		}
	}
	if s.owner != nil && !pushedToHistory {
		for y := top; y < top+n && y < bottom; y++ {
			s.owner.dropPlacementsOnLine(s.ids[y])
		}
	}
	copy(s.lines[top:bottom-n], s.lines[top+n:bottom])
	copy(s.wrapped[top:bottom-n], s.wrapped[top+n:bottom])
	copy(s.ids[top:bottom-n], s.ids[top+n:bottom])
	for y := bottom - n; y < bottom; y++ {
		s.lines[y] = makeLine(s.w)
		s.wrapped[y] = false
		s.ids[y] = nextLineID()
	}
	s.cur.X = 0
	s.cur.pendingWrap = false
}

func (s *Screen) setMargins(top, bottom int) {
	if top < 0 {
		top = 0
	}
	if bottom > s.h {
		bottom = s.h
	}
	if top >= bottom {
		top, bottom = 0, s.h
	}
	s.scrollTop, s.scrollBottom = top, bottom
	s.moveTo(0, 0, false)
	s.cur.Y = s.scrollTop
}

func (s *Screen) markWrapped(y int) {
	if y >= 0 && y < len(s.wrapped) {
		s.wrapped[y] = true
	}
}

func (s *Screen) resize(width, height int) {
	if width <= 0 || height <= 0 || (width == s.w && height == s.h) {
		return
	}
	if s.reflow && (width != s.w || height != s.h) && s.w > 0 && s.h > 0 {
		s.resizeReflow(width, height)
		return
	}
	lines := make([][]Cell, height)
	for y := 0; y < height; y++ {
		lines[y] = makeLine(width)
		if y < s.h {
			copy(lines[y], s.lines[y])
		}
	}
	wrapped := make([]bool, height)
	copy(wrapped, s.wrapped)
	// Line identities must cover the new height too: clear() walks ids by
	// s.h, and the alternate screen grows here whenever the window gains a
	// row before tmux switches to it.
	ids := make([]uint64, height)
	copy(ids, s.ids)
	for y := s.h; y < height; y++ {
		ids[y] = nextLineID()
	}
	if height < s.h && s.owner != nil {
		for y := height; y < s.h; y++ {
			s.owner.dropPlacementsOnLine(s.ids[y])
		}
	}
	s.lines, s.wrapped, s.ids = lines, wrapped, ids
	s.w, s.h = width, height
	s.tabs = resizeTabs(s.tabs, width)
	s.scrollTop, s.scrollBottom = 0, height
	s.lastX, s.lastY = -1, -1
	s.cur.X = clamp(s.cur.X, 0, width-1)
	s.cur.Y = clamp(s.cur.Y, 0, height-1)
	s.cur.pendingWrap = false
	s.saved.X = clamp(s.saved.X, 0, width-1)
	s.saved.Y = clamp(s.saved.Y, 0, height-1)
}

func resizeTabs(old []bool, width int) []bool {
	t := defaultTabs(width)
	copy(t, old)
	return t
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
