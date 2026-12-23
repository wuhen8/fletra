package ui

import (
	"fmt"
	"time"
	"unicode"
)

// xtermMouseButton maps the UI's button order (0 primary, 1 secondary,
// 2 middle) to X10/SGR button numbers (0 left, 1 middle, 2 right).
func xtermMouseButton(b int) (int, bool) {
	switch b {
	case 0:
		return 0, true
	case 1:
		return 2, true
	case 2:
		return 1, true
	}
	return 0, false
}

// mouseCell converts a canvas point to a zero-based terminal cell, refusing
// points outside the grid so stray clicks in the padding are not reported.
func (ts *termState) mouseCell(x, y float32) (int, int, bool) {
	g := ts.geom
	if g.cols < 1 || g.rows < 1 || g.cellW <= 0 || g.cellH <= 0 {
		return 0, 0, false
	}
	x -= g.localX
	y -= g.localY
	if x < 0 || y < 0 {
		return 0, 0, false
	}
	col := int(x / g.cellW)
	row := int(y / g.cellH)
	if col < 0 || col >= g.cols || row < 0 || row >= g.rows {
		return 0, 0, false
	}
	return col, row, true
}

// writeTermMouse sends one press, motion or release report using SGR
// encoding when the program enabled it and X10 bytes otherwise.
func (d *desk) writeTermMouse(ts *termState, button, col, row int, motion, release bool) {
	if ts.shellWriter() == nil || !ts.modes.reporting() {
		return
	}
	if motion && !ts.modes.mouseButton && !ts.modes.mouseAny {
		return
	}
	if release && ts.modes.mouseX10 && !ts.modes.mouseNormal && !ts.modes.mouseButton && !ts.modes.mouseAny {
		return
	}
	b := button
	if motion {
		b |= 32
	}
	var seq []byte
	if ts.modes.sgr {
		final := byte('M')
		if release {
			final = 'm'
		}
		seq = []byte(fmt.Sprintf("\x1b[<%d;%d;%d%c", b, col+1, row+1, final))
	} else if ts.modes.urxvt {
		if release {
			b = 3
		}
		seq = []byte(fmt.Sprintf("\x1b[%d;%d;%dM", b+32, col+1, row+1))
	} else if ts.modes.utf8Mouse {
		if release {
			b = 3
		}
		seq = mouseUTF8(b, col, row)
	} else {
		if release {
			b = 3
		}
		if col > 222 {
			col = 222
		}
		if row > 222 {
			row = 222
		}
		seq = []byte{0x1b, '[', 'M', byte(32 + b), byte(33 + col), byte(33 + row)}
	}
	_ = ts.pushInput(seq)
}

// mouseUTF8 encodes X10 mouse bytes as UTF-8 code points, the 1005
// encoding used by terminals that need coordinates beyond 223 columns.
func mouseUTF8(button, col, row int) []byte {
	out := []byte("\x1b[M")
	for _, r := range []rune{rune(32 + button), rune(33 + col), rune(33 + row)} {
		out = append(out, string(r)...)
	}
	return out
}

// selectWordAt implements double-click selection: a run of letters, digits
// and underscore, or the punctuation/whitespace run under the pointer.
func (ts *termState) selectWordAt(pos termPos) {
	text, cols := termLineParts(ts, pos.line)
	runes := []rune(text)
	if len(runes) == 0 || len(cols) == 0 {
		return
	}
	idx := -1
	for i, c := range cols {
		if c == pos.x {
			idx = i
			break
		}
	}
	if idx < 0 {
		for i, c := range cols {
			if c <= pos.x {
				idx = i
			}
		}
	}
	if idx < 0 || idx >= len(runes) {
		return
	}
	class := func(r rune) int {
		switch {
		case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			return 1
		case unicode.IsSpace(r):
			return 0
		}
		return 2
	}
	k := class(runes[idx])
	start, end := idx, idx
	for start > 0 && class(runes[start-1]) == k {
		start--
	}
	for end < len(runes)-1 && class(runes[end+1]) == k {
		end++
	}
	ts.stopSelectionAutoScroll()
	ts.selDragGen++
	ts.sel = termSelection{
		active: true,
		anchor: termPos{line: pos.line, x: cols[start]},
		focus:  termPos{line: pos.line, x: cols[end]},
	}
}

// selectLineAt implements triple-click selection.
func (ts *termState) selectLineAt(pos termPos) {
	width := ts.emu.Width()
	if width < 1 {
		return
	}
	ts.stopSelectionAutoScroll()
	ts.selDragGen++
	ts.sel = termSelection{
		active: true,
		anchor: termPos{line: pos.line, x: 0},
		focus:  termPos{line: pos.line, x: width - 1},
	}
}

func (ts *termState) pointerPos(x, y float32) (termPos, bool) {
	g := ts.geom
	if g.cols < 1 || g.rows < 1 || g.cellW <= 0 || g.cellH <= 0 {
		return termPos{}, false
	}
	// Pointer events arrive relative to the canvas; offX/offY also include
	// the canvas's window position for painting. Using them here made
	// selection fail everywhere except a canvas at (0, 0).
	x -= g.localX
	y -= g.localY
	if x < 0 || y < 0 {
		return termPos{}, false
	}
	col := int(x / g.cellW)
	row := int(y / g.cellH)
	if col < 0 || col >= g.cols || row < 0 || row >= g.rows {
		return termPos{}, false
	}
	line := g.history - g.scroll + row
	if line < 0 || line >= g.history+g.rows {
		return termPos{}, false
	}
	return termPos{line: line, x: ts.cellStart(line, col, g.history)}, true
}

// syncScrollback refreshes the cached history length and keeps the content
// under a scrolled viewport stable when new output arrives. Selection uses the
// same line coordinates as the painter, so both must agree before extending a
// selection.
// resizeEmulator preserves owner anchors across a reflow. Selection,
// prompt marks and search hits are absolute buffer rows; the emulator's
// reflow map translates them to the new rows.
func (ts *termState) resizeEmulator(cols, rows int) {
	if ts == nil || ts.emu == nil {
		return
	}
	oldHist := ts.screenHistory()
	type anchor struct {
		line, x int
		ok      bool
	}
	var selA, selB anchor
	if ts.sel.active {
		selA = anchor{ts.sel.anchor.line, ts.sel.anchor.x, true}
		selB = anchor{ts.sel.focus.line, ts.sel.focus.x, true}
	}
	oldPrompts := append([]termPromptMark(nil), ts.prompts...)
	oldScroll := ts.scroll
	topLine, topX := oldHist-oldScroll, 0
	ts.emu.Resize(cols, rows)
	mapOne := func(line, x int) (int, int, bool) {
		if line < oldHist {
			return ts.emu.MapMainAnchor(line, x)
		}
		// Screen rows are history+row; the map includes them too.
		return ts.emu.MapMainAnchor(line, x)
	}
	if ts.sel.active {
		al, ax, okA := mapOne(selA.line, selA.x)
		fl, fx, okF := mapOne(selB.line, selB.x)
		if okA && okF {
			ts.sel.anchor = termPos{line: al, x: ax}
			ts.sel.focus = termPos{line: fl, x: fx}
		} else {
			ts.sel = termSelection{}
		}
	}
	if len(oldPrompts) > 0 {
		out := ts.prompts[:0]
		for _, mark := range oldPrompts {
			if line, _, ok := mapOne(mark.line, 0); ok {
				mark.line = line
				if mark.promptEndLine >= 0 {
					if l, _, ok := mapOne(mark.promptEndLine, mark.promptEndCol); ok {
						mark.promptEndLine = l
					}
				}
				if mark.commandLine >= 0 {
					if l, _, ok := mapOne(mark.commandLine, 0); ok {
						mark.commandLine = l
					}
				}
				out = append(out, mark)
			}
		}
		ts.prompts = out
	}
	newHist := ts.emu.ScrollbackLen()
	if oldScroll > 0 {
		if nl, nx, ok := ts.emu.MapMainAnchor(topLine, topX); ok {
			ts.scroll = min(max(newHist-nl, 0), newHist)
			_ = nx
		}
	}
	ts.lastDropped = ts.emu.HistoryDropped()
	ts.lastHistory = newHist
	ts.emu.PruneImages()
	if ts.search.active {
		ts.rebuildSearch()
	}
}

// shiftAnchors moves absolute-line anchors after oldest history rows were
// evicted. The screen itself does not move.
func (ts *termState) shiftAnchors(delta int) {
	if delta <= 0 || ts.emu == nil {
		return
	}
	shift := func(line int) int { return max(0, line-delta) }
	if ts.sel.active {
		ts.sel.anchor.line = shift(ts.sel.anchor.line)
		ts.sel.focus.line = shift(ts.sel.focus.line)
	}
	if len(ts.prompts) > 0 {
		out := ts.prompts[:0]
		for _, mark := range ts.prompts {
			line := mark.line - delta
			if line >= 0 {
				out = append(out, termPromptMark{line: line})
			}
		}
		ts.prompts = out
	}
	if ts.search.active {
		ts.rebuildSearch()
	}
}

func (ts *termState) syncScrollback() int {
	if ts.emu == nil {
		return ts.lastHistory
	}
	if ts.emu.IsAltScreen() {
		// The alternate screen has no history of its own. The main screen's
		// scrollback belongs to whatever ran before the full-screen program,
		// so keeping an offset here would hide the program's repaints (tmux
		// copy-mode, vim, less) behind unrelated old lines.
		ts.scroll = 0
		ts.lastHistory = 0
		ts.geom.history = 0
		ts.geom.scroll = 0
		return 0
	}
	history := ts.emu.ScrollbackLen()
	if ts.lastHistory > 0 && history > ts.lastHistory {
		delta := history - ts.lastHistory
		// While a selection is live, keep the selected lines under the pointer
		// instead of letting streaming output pull the viewport out from under
		// them. Without this, selecting a busy log makes the highlight drift.
		if ts.scroll > 0 || ts.sel.dragging || ts.sel.active {
			ts.scroll += delta
		}
	}
	if d := ts.emu.HistoryDropped(); d > ts.lastDropped {
		delta := int(d - ts.lastDropped)
		ts.shiftAnchors(delta)
		if ts.scroll > 0 || ts.sel.dragging || ts.sel.active {
			ts.scroll += delta
		}
		ts.lastDropped = d
		ts.emu.PruneImages()
	}
	if ts.scroll > history {
		ts.scroll = history
	}
	if ts.scroll < 0 {
		ts.scroll = 0
	}
	ts.lastHistory = history
	ts.geom.history = history
	ts.geom.scroll = ts.scroll
	return history
}

func (ts *termState) scrollView(lines int) {
	history := ts.syncScrollback()
	ts.scroll -= lines
	if ts.scroll > history {
		ts.scroll = history
	}
	if ts.scroll < 0 {
		ts.scroll = 0
	}
	ts.geom.history = history
	ts.geom.scroll = ts.scroll
}

// selectionPointer maps a pointer to the nearest cell. Unlike pointerPos it
// does not reject positions outside the canvas: those become edge positions so
// a drag can scroll past the top or bottom while selecting a long log.
func (ts *termState) selectionPointer(x, y float32) (termPos, int, int, int, float32, bool) {
	g := ts.geom
	if g.cols < 1 || g.rows < 1 || g.cellW <= 0 || g.cellH <= 0 {
		return termPos{}, 0, 0, 0, 0, false
	}
	ts.syncScrollback()
	g = ts.geom
	lx, ly := x-g.localX, y-g.localY
	col := int(lx / g.cellW)
	if col < 0 {
		col = 0
	}
	if col >= g.cols {
		col = g.cols - 1
	}
	row, edge, dist := 0, 0, float32(0)
	switch {
	case ly < 0:
		edge, dist = -1, -ly
	case ly >= float32(g.rows)*g.cellH:
		row, edge, dist = g.rows-1, 1, ly-float32(g.rows)*g.cellH
	default:
		row = int(ly / g.cellH)
		if row < 0 {
			row = 0
		}
		if row >= g.rows {
			row = g.rows - 1
		}
	}
	line := g.history - g.scroll + row
	total := g.history + g.rows
	if line < 0 {
		line = 0
	}
	if line >= total {
		line = total - 1
	}
	col = ts.cellStart(line, col, g.history)
	return termPos{line: line, x: col}, row, col, edge, dist, true
}

func (ts *termState) selectionFocusAtPointer() {
	g := ts.geom
	if g.cols < 1 || g.rows < 1 {
		return
	}
	row := ts.sel.pointerRow
	if row < 0 {
		row = 0
	}
	if row >= g.rows {
		row = g.rows - 1
	}
	col := ts.sel.pointerCol
	if col < 0 {
		col = 0
	}
	if col >= g.cols {
		col = g.cols - 1
	}
	line := g.history - g.scroll + row
	total := g.history + g.rows
	if line < 0 {
		line = 0
	}
	if line >= total {
		line = total - 1
	}
	col = ts.cellStart(line, col, g.history)
	ts.sel.focus = termPos{line: line, x: col}
	ts.sel.active = ts.sel.focus != ts.sel.anchor
}

// scrollSelectionStep scrolls one step while the pointer is held above or
// below the viewport, then moves the selection endpoint to the edge row. The
// step grows with distance so dragging far outside a tall log is not a one-line
// crawl.
func (ts *termState) scrollSelectionStep(edge int, dist float32) bool {
	if edge == 0 || ts.geom.cellH <= 0 {
		return false
	}
	history := ts.syncScrollback()
	step := 1 + int(dist/ts.geom.cellH)
	if step > 8 {
		step = 8
	}
	old := ts.scroll
	if edge < 0 {
		ts.scroll += step
	} else {
		ts.scroll -= step
	}
	if ts.scroll > history {
		ts.scroll = history
	}
	if ts.scroll < 0 {
		ts.scroll = 0
	}
	ts.geom.history = history
	ts.geom.scroll = ts.scroll
	ts.selectionFocusAtPointer()
	return ts.scroll != old
}

func (ts *termState) stopSelectionAutoScroll() {
	ts.selScrollSeq++
	ts.selScrollTimer = false
}

// scheduleTermSelectionScroll keeps scrolling while the pointer stays at an
// edge. Pointer events alone stop when the mouse stops moving, so a short
// timer chain is needed to reach a log line far outside the viewport.
func (d *desk) scheduleTermSelectionScroll(ts *termState) {
	if d.win == nil || !ts.sel.dragging || ts.sel.edge == 0 || ts.selScrollTimer {
		return
	}
	// One timer chain per drag. Pointer events at an edge arrive many times a
	// second; rescheduling the timer for each of them starves it, so repeated
	// edge moves only update edgeDist and let the running timer read it.
	ts.selScrollTimer = true
	seq, gen := ts.selScrollSeq, ts.selDragGen
	time.AfterFunc(50*time.Millisecond, func() {
		// Only the terminal's rows move while the pointer holds a selection
		// at an edge: rebuilding the view for each step would take the drag
		// element away and make the highlight stutter.
		d.updateFrame(func() {
			if !ts.sel.dragging || ts.selDragGen != gen || ts.selScrollSeq != seq || ts.sel.edge == 0 {
				// A stale timer must not clear the flag of a newer chain. When
				// this timer belongs to the current drag, it is the one that
				// ended, so clear it.
				if ts.selDragGen == gen && ts.selScrollSeq == seq {
					ts.selScrollTimer = false
				}
				return
			}
			if !ts.scrollSelectionStep(ts.sel.edge, ts.sel.edgeDist) {
				ts.selScrollTimer = false
				return
			}
			ts.selScrollTimer = false
			d.requestTerminalFrame(ts)
			d.scheduleTermSelectionScroll(ts)
		})
	})
}
