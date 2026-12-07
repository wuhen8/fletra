package term

import (
	"slices"
	"unsafe"
)

const (
	defaultScrollback = 10000
	minHistoryBytes   = 16 << 20
	maxHistoryBytes   = 1 << 30
	historyCellBytes  = int(unsafe.Sizeof(Cell{}))
	historyLineBytes  = 112
)

// defaultHistoryBytes returns the byte budget for a line limit. It keeps a
// wide desktop terminal from turning the line count into unbounded memory,
// while still allowing the full count the user asked for at ordinary widths.
func defaultHistoryBytes(maxLines int) int {
	if maxLines <= 0 {
		return minHistoryBytes
	}
	budget := maxLines * (10 << 10)
	if budget < minHistoryBytes {
		budget = minHistoryBytes
	}
	if budget > maxHistoryBytes {
		budget = maxHistoryBytes
	}
	return budget
}

// Scrollback stores lines that have scrolled off the top of the main screen.
// It is a ring: dropping the oldest line does not move every remaining row.
type Scrollback struct {
	owner   *Emulator
	lines   []([]Cell)
	wrapped []bool
	widths  []int
	ids     []uint64

	head, count int
	maxLines    int
	maxBytes    int
	bytes       int
	dropped     uint64
}

func newScrollback(max int) *Scrollback {
	if max <= 0 {
		max = defaultScrollback
	}
	s := &Scrollback{maxLines: max, maxBytes: defaultHistoryBytes(max)}
	s.lines = make([][]Cell, max)
	s.wrapped = make([]bool, max)
	s.widths = make([]int, max)
	s.ids = make([]uint64, max)
	return s
}

func lineCost(line []Cell, wrapped bool, width int) int {
	cost := historyLineBytes + len(line)*historyCellBytes
	for i := range line {
		cost += len(line[i].Content)
	}
	if width > len(line) {
		cost += (width - len(line)) * historyCellBytes
	}
	if wrapped {
		cost += 8
	}
	return cost
}

func (s *Scrollback) push(line []Cell, wrapped bool, width int) {
	s.pushID(line, wrapped, width, 0)
}

// pushID keeps the line identity the screen row had, so an image anchored to
// that row can still find it after the row scrolls into history.
func (s *Scrollback) pushID(line []Cell, wrapped bool, width int, id uint64) {
	s.pushLine(line, wrapped, width, id, true)
}

// pushLine stores a line. clone is false when reflow already owns the slice
// and is handing it over, which avoids copying every row twice.
func (s *Scrollback) pushLine(line []Cell, wrapped bool, width int, id uint64, clone bool) {
	if s == nil || s.maxLines <= 0 {
		return
	}
	if id == 0 {
		id = nextLineID()
	}
	if width <= 0 {
		width = len(line)
	}
	if !wrapped {
		last := -1
		for i := len(line) - 1; i >= 0; i-- {
			if !line[i].IsBlank() {
				last = i
				break
			}
		}
		line = line[:last+1]
	}
	cloned := line
	if clone {
		cloned = slices.Clone(line)
	}
	cost := lineCost(cloned, wrapped, width)
	if s.count == len(s.lines) {
		idx := s.head
		s.bytes -= lineCost(s.lines[idx], s.wrapped[idx], s.widths[idx])
		s.lines[idx] = cloned
		s.wrapped[idx] = wrapped
		s.widths[idx] = width
		s.ids[idx] = id
		s.head = (s.head + 1) % len(s.lines)
		s.dropped++
	} else {
		idx := (s.head + s.count) % len(s.lines)
		s.lines[idx] = cloned
		s.wrapped[idx] = wrapped
		s.widths[idx] = width
		s.ids[idx] = id
		s.count++
	}
	s.bytes += cost
	for s.count > s.maxLines {
		s.dropOldest()
	}
	for s.bytes > s.maxBytes && s.count > 0 {
		s.dropOldest()
	}
}

func (s *Scrollback) dropOldest() {
	if s == nil || s.count == 0 {
		return
	}
	idx := s.head
	if s.owner != nil {
		s.owner.dropPlacementsOnLine(s.ids[idx])
	}
	s.bytes -= lineCost(s.lines[idx], s.wrapped[idx], s.widths[idx])
	s.lines[idx] = nil
	s.wrapped[idx] = false
	s.widths[idx] = 0
	s.ids[idx] = 0
	s.head = (s.head + 1) % len(s.lines)
	s.count--
	s.dropped++
}

func (s *Scrollback) len() int {
	if s == nil {
		return 0
	}
	return s.count
}

func (s *Scrollback) index(i int) int {
	return (s.head + i) % len(s.lines)
}

func (s *Scrollback) line(i int) []Cell {
	if s == nil || i < 0 || i >= s.count {
		return nil
	}
	return s.lines[s.index(i)]
}

func (s *Scrollback) wrappedAt(i int) bool {
	if s == nil || i < 0 || i >= s.count {
		return false
	}
	return s.wrapped[s.index(i)]
}

func (s *Scrollback) idAt(i int) uint64 {
	if s == nil || i < 0 || i >= s.count {
		return 0
	}
	return s.ids[s.index(i)]
}

func (s *Scrollback) widthAt(i int) int {
	if s == nil || i < 0 || i >= s.count {
		return 0
	}
	return s.widths[s.index(i)]
}

func (s *Scrollback) clear() {
	if s == nil {
		return
	}
	if s.owner != nil {
		for i := 0; i < s.count; i++ {
			s.owner.dropPlacementsOnLine(s.idAt(i))
		}
	}
	s.lines = make([][]Cell, s.maxLines)
	s.wrapped = make([]bool, s.maxLines)
	s.widths = make([]int, s.maxLines)
	s.ids = make([]uint64, s.maxLines)
	s.head, s.count, s.bytes = 0, 0, 0
}

func (s *Scrollback) setMax(max int) {
	if s == nil || max <= 0 || max == s.maxLines {
		return
	}
	old := s
	dropped := old.dropped
	s.maxLines = max
	s.maxBytes = defaultHistoryBytes(max)
	s.lines = make([][]Cell, max)
	s.wrapped = make([]bool, max)
	s.widths = make([]int, max)
	s.ids = make([]uint64, max)
	s.head, s.count, s.bytes = 0, 0, 0
	start := 0
	if old.count > max {
		start = old.count - max
		dropped += uint64(start)
	}
	for i := start; i < old.count; i++ {
		s.pushID(old.line(i), old.wrappedAt(i), old.widthAt(i), old.idAt(i))
	}
	s.dropped = dropped
}

func (s *Scrollback) setMixed(lines [][]Cell, wrapped []bool, widths []int) {
	s.setMixedIDs(lines, wrapped, widths, nil)
}

func (s *Scrollback) setMixedIDs(lines [][]Cell, wrapped []bool, widths []int, ids []uint64) {
	if s == nil {
		return
	}
	s.clear()
	for i := range lines {
		w := 0
		if i < len(widths) {
			w = widths[i]
		}
		var id uint64
		if i < len(ids) {
			id = ids[i]
		}
		wr := i < len(wrapped) && wrapped[i]
		s.pushLine(lines[i], wr, w, id, false)
	}
}

func (s *Scrollback) setUniform(lines [][]Cell, wrapped []bool, width int) {
	widths := make([]int, len(lines))
	for i := range widths {
		widths[i] = width
	}
	s.setMixed(lines, wrapped, widths)
}

// droppedLines is the number of oldest lines evicted so far. Owners use the
// change in this counter to shift absolute line anchors.
func (s *Scrollback) droppedLines() uint64 {
	if s == nil {
		return 0
	}
	return s.dropped
}

// bytesUsed and budget are exposed for tests and diagnostics.
func (s *Scrollback) bytesUsed() int {
	if s == nil {
		return 0
	}
	return s.bytes
}

func (s *Scrollback) budget() int {
	if s == nil {
		return 0
	}
	return s.maxBytes
}
