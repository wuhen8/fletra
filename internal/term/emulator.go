package term

import (
	"bytes"
	"image/color"
	"io"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// Callbacks are terminal events the host wants to observe.
type Callbacks struct {
	Bell func()
}

type modes struct {
	autowrap      bool
	insert        bool
	origin        bool
	cursorVisible bool
	newline       bool
	reverse       bool
	win32Input    bool
	sixelScroll   bool
}

// Emulator is a VT-style terminal emulator. It parses output bytes, maintains
// a cell grid and scrollback, and answers terminal queries.
type Emulator struct {
	main, alt *Screen
	scr       *Screen
	m         modes
	cb        Callbacks
	parser    parser

	g      [4]int // 0 = ASCII, 1 = DEC special graphics
	shift  int    // active GL set: 0..3
	single int    // one-shot SS2/SS3 set, -1 when none

	cellPixelsW, cellPixelsH int
	local                    bool

	palette                 [256]color.RGBA
	paletteInit             bool
	defFG, defBG, defCursor color.RGBA
	hasDefaults             bool

	images         map[uint32]*Image
	imageOrder     []uint32
	imageBytes     int
	nextImage      uint32
	placements     map[uint32]*ImagePlacement
	placementOrder []uint32
	nextPlacement  uint32
	virtuals       map[uint32][]*VirtualPlacement
	kittyPending   map[string]kittyChunk
	imageJobs      chan imageJob
	imageResults   chan imageResult
	imageOnce      sync.Once
	imageCloseOnce sync.Once
	imagePending   atomic.Int32

	link Link

	altSaved    Cursor
	hasAltSaved bool

	replyMu   sync.Mutex
	replyCond *sync.Cond
	replies   []byte
	closed    bool
}

// NewEmulator creates an emulator with the given screen size.
func NewEmulator(w, h int) *Emulator {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	e := &Emulator{}
	e.m.autowrap = true
	e.m.cursorVisible = true
	e.main = newScreen(w, h, &e.m, false, newScrollback(defaultScrollback), true)
	e.alt = newScreen(w, h, &e.m, true, nil, false)
	e.main.owner, e.alt.owner = e, e
	e.main.sb.owner = e
	e.scr = e.main
	e.single = -1
	e.replyCond = sync.NewCond(&e.replyMu)
	e.palette = basicColors
	e.paletteInit = true
	return e
}

// Write feeds terminal output into the emulator.
func (e *Emulator) Write(p []byte) (int, error) {
	if e == nil || len(p) == 0 {
		return len(p), nil
	}
	e.parser.feed(e, p)
	return len(p), nil
}

// WriteString feeds a string into the emulator.
func (e *Emulator) WriteString(s string) (int, error) {
	return e.Write([]byte(s))
}

// Read returns queued terminal replies, blocking until one is available or
// the emulator is closed.
func (e *Emulator) Read(p []byte) (int, error) {
	if e == nil {
		return 0, io.EOF
	}
	e.replyMu.Lock()
	defer e.replyMu.Unlock()
	for len(e.replies) == 0 && !e.closed {
		e.replyCond.Wait()
	}
	if len(e.replies) == 0 && e.closed {
		return 0, io.EOF
	}
	n := copy(p, e.replies)
	e.replies = e.replies[n:]
	return n, nil
}

func (e *Emulator) reply(s string) {
	if s == "" {
		return
	}
	e.replyMu.Lock()
	e.replies = append(e.replies, s...)
	e.replyCond.Signal()
	e.replyMu.Unlock()
}

// Close releases blocked readers.
func (e *Emulator) Close() {
	e.imageCloseOnce.Do(func() {
		if e.imageJobs != nil {
			close(e.imageJobs)
		}
	})
	e.replyMu.Lock()
	e.closed = true
	e.replyCond.Broadcast()
	e.replyMu.Unlock()
}

// SetLocal marks this terminal as a local shell. Kitty file and temporary
// file media are only read for local terminals: over SSH the path belongs to
// the remote host and would be a local-file read primitive.
func (e *Emulator) SetLocal(local bool) { e.local = local }

// Width returns the active screen width.
func (e *Emulator) Width() int { return e.scr.w }

// Height returns the active screen height.
func (e *Emulator) Height() int { return e.scr.h }

// CursorPosition returns the active cursor position.
func (e *Emulator) CursorPosition() cursorPos {
	return e.scr.cur.pos()
}

// CursorHidden reports whether the cursor is hidden.
func (e *Emulator) CursorHidden() bool { return e.scr.cur.Hidden }

// IsAltScreen reports whether the alternate screen is active.
func (e *Emulator) IsAltScreen() bool { return e.scr == e.alt }

// ReverseVideo reports DECSCNM.
func (e *Emulator) ReverseVideo() bool { return e.m.reverse }

// CursorStyle returns the DECSCUSR style of the active screen, 0 for the
// owner's default.
func (e *Emulator) CursorStyle() int { return e.scr.cur.CursorStyle }

// KittyFlags returns the active screen's kitty keyboard flags.
func (e *Emulator) KittyFlags() int { return e.scr.kittyFlags }

// SetCellPixels tells the emulator the size of one character cell. Zero
// leaves XTWINOPS pixel reports unanswered rather than lying.
func (e *Emulator) SetCellPixels(w, h int) {
	e.cellPixelsW, e.cellPixelsH = max(w, 0), max(h, 0)
}

// Win32Input reports DECSET 9001.
func (e *Emulator) Win32Input() bool { return e.m.win32Input }

// SetCallbacks installs terminal event callbacks.
func (e *Emulator) SetCallbacks(cb Callbacks) { e.cb = cb }

// CellAt returns the active screen cell at x, y, or nil if out of bounds.
func (e *Emulator) CellAt(x, y int) *Cell { return e.scr.cellAt(x, y) }

// ScrollbackLen returns the main screen scrollback length.
func (e *Emulator) ScrollbackLen() int { return e.main.sb.len() }

// Scrollback returns the main screen scrollback.
func (e *Emulator) Scrollback() *Scrollback { return e.main.sb }

// ScrollbackCellAt returns a scrollback cell, or nil.
func (e *Emulator) ScrollbackCellAt(x, y int) *Cell {
	line := e.main.sb.line(y)
	if line == nil || x < 0 || x >= len(line) {
		return nil
	}
	return &line[x]
}

// ScrollbackWrapped reports whether scrollback line y continues on the next.
func (e *Emulator) ScrollbackWrapped(y int) bool { return e.main.sb.wrappedAt(y) }

// LineWrapped reports whether active screen row y continues on the next.
func (e *Emulator) LineWrapped(y int) bool {
	if y < 0 || y >= len(e.scr.wrapped) {
		return false
	}
	return e.scr.wrapped[y]
}

// ClearScrollback clears the main screen scrollback.
func (e *Emulator) ClearScrollback() {
	if e == nil || e.main == nil {
		return
	}
	e.main.sb.clear()
	e.PruneImages()
}

// HistoryDropped reports how many oldest scrollback lines have been evicted.
func (e *Emulator) HistoryDropped() uint64 {
	if e == nil || e.main == nil || e.main.sb == nil {
		return 0
	}
	return e.main.sb.droppedLines()
}

// MapMainAnchor maps an absolute main-buffer position across the last
// main-screen reflow. Line 0 is the oldest retained history row.
func (e *Emulator) MapMainAnchor(line, x int) (int, int, bool) {
	if e == nil || e.main == nil {
		return 0, 0, false
	}
	return e.main.MapAnchor(line, x)
}

// SetScrollbackSize changes the scrollback limit.
func (e *Emulator) SetScrollbackSize(n int) { e.main.sb.setMax(n) }

// String returns the visible screen as plain text, trimming trailing spaces
// and leading/trailing blank lines.
func (e *Emulator) String() string {
	var b strings.Builder
	for y := 0; y < e.scr.h; y++ {
		var line strings.Builder
		for x := 0; x < e.scr.w; x++ {
			c := e.scr.lines[y][x]
			if c.Width == 0 {
				continue
			}
			if c.Content != "" {
				line.WriteString(c.Content)
			} else {
				line.WriteByte(' ')
			}
		}
		b.WriteString(strings.TrimRight(line.String(), " "))
		if y != e.scr.h-1 {
			b.WriteByte('\n')
		}
	}
	return strings.TrimSpace(b.String())
}

// Resize resizes both screens. The main screen reflows; the alternate screen
// truncates or pads.
func (e *Emulator) Resize(w, h int) {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if w == e.scr.w && h == e.scr.h {
		return
	}
	e.main.resize(w, h)
	e.alt.resize(w, h)
	e.scr.cur.X = clamp(e.scr.cur.X, 0, w-1)
	e.scr.cur.Y = clamp(e.scr.cur.Y, 0, h-1)
	e.scr.cur.pendingWrap = false
}

// Reset clears the active screen and returns the terminal to its defaults.
func (e *Emulator) Reset() {
	e.m = modes{autowrap: true, cursorVisible: true}
	e.scr = e.main
	e.main.clear()
	e.main.cur = Cursor{}
	e.main.saved = Cursor{}
	e.main.scrollTop, e.main.scrollBottom = 0, e.main.h
	e.alt.clear()
	e.g = [4]int{}
	e.shift, e.single = 0, -1
	e.main.cur.CursorStyle, e.alt.cur.CursorStyle = 0, 0
	e.main.tabs, e.alt.tabs = defaultTabs(e.main.w), defaultTabs(e.alt.w)
	e.link = Link{}
	e.clearImages()
}

func (e *Emulator) switchAlt(on bool) {
	if on {
		if e.scr == e.alt {
			return
		}
		e.altSaved = e.main.cur
		e.hasAltSaved = true
		e.alt.cur = e.main.cur
		e.alt.cur.X, e.alt.cur.Y = 0, 0
		e.alt.cur.pendingWrap = false
		e.alt.clear()
		e.scr = e.alt
		return
	}
	if e.scr != e.alt {
		return
	}
	e.scr = e.main
	if e.hasAltSaved {
		e.main.cur = e.altSaved
		e.hasAltSaved = false
	}
}

func (e *Emulator) saveCursor() {
	e.scr.saved = e.scr.cur
	e.scr.saved.pendingWrap = false
}

func (e *Emulator) restoreCursor() {
	e.scr.cur = e.scr.saved
	e.scr.cur.pendingWrap = false
}

func (e *Emulator) setPrivateMode(mode int, on bool) {
	switch mode {
	case 1: // DECCKM: input handled by the host
	case 3: // 132 columns: not supported
	case 4:
		e.m.insert = on
	case 5:
		e.m.reverse = on
	case 6:
		e.m.origin = on
		e.scr.moveTo(0, 0, on)
	case 7:
		e.m.autowrap = on
		if !on {
			e.scr.cur.pendingWrap = false
		}
	case 12: // cursor blink: not tracked
	case 25:
		e.m.cursorVisible = on
		e.scr.cur.Hidden = !on
	case 80:
		e.m.sixelScroll = on
	case 9001:
		if runtime.GOOS == "windows" {
			e.m.win32Input = on
		}
	case 47, 1047:
		e.switchAlt(on)
	case 1048:
		if on {
			e.saveCursor()
		} else {
			e.restoreCursor()
		}
	case 1049:
		if on {
			e.saveCursor()
			e.switchAlt(true)
		} else {
			e.switchAlt(false)
			e.restoreCursor()
		}
	case 1000, 1002, 1003, 1004, 1005, 1006, 1007, 1015, 2004, 2026:
		// Input/mouse/synchronized-output modes are handled by the host.
	}
}

func (e *Emulator) control(b byte) {
	s := e.scr
	switch b {
	case 0x07:
		if e.cb.Bell != nil {
			e.cb.Bell()
		}
	case 0x08:
		s.backspace()
	case 0x09:
		s.tab()
	case 0x0a, 0x0b, 0x0c:
		s.index()
		if e.m.newline {
			s.carriageReturn()
		}
	case 0x0d:
		s.carriageReturn()
	case 0x0e:
		e.setShift(1)
	case 0x0f:
		e.setShift(0)
	case 0x18, 0x1a:
		e.parser.resetSequence()
	}
}

func (e *Emulator) printRune(r rune) {
	if e.single >= 0 {
		old := e.scr.cur.Charset
		e.scr.cur.Charset = e.g[e.single]
		e.scr.writeRune(r, e.scr.cur.Style, e.link)
		e.scr.cur.Charset = old
		e.single = -1
		return
	}
	e.scr.writeRune(r, e.scr.cur.Style, e.link)
}

func (e *Emulator) setShift(g int) {
	e.shift = g
	e.scr.cur.Charset = e.g[g]
}

func (e *Emulator) setCharset(g int, dec bool) {
	if g < 0 || g > 3 {
		return
	}
	v := 0
	if dec {
		v = 1
	}
	e.g[g] = v
	if e.shift == g {
		e.scr.cur.Charset = v
	}
}

func (e *Emulator) handleOSC(payload []byte) {
	if len(payload) == 0 {
		return
	}
	code, rest, _ := bytes.Cut(payload, []byte(";"))
	n, _ := strconv.Atoi(string(code))
	switch n {
	case 8:
		// 8 ; params ; URI
		_, uri, ok := bytes.Cut(rest, []byte(";"))
		if !ok {
			e.link = Link{}
			return
		}
		e.link = Link{URL: string(uri)}
	case 4:
		e.handleOSCPalette(string(rest))
	case 10, 11, 12:
		e.handleOSCDefaultColor(n, string(rest))
	case 104:
		e.handleOSCResetPalette(string(rest))
	case 1337:
		e.handleITerm2(string(rest))
	case 110:
		e.defFG = defaultXColor(10)
		e.hasDefaults = true
	case 111:
		e.defBG = defaultXColor(11)
		e.hasDefaults = true
	case 112:
		e.defCursor = defaultXColor(12)
		e.hasDefaults = true
	case 0, 1, 2, 7, 9, 52, 133:
		// Title, colors, clipboard, notifications and prompt marks are
		// handled by the host's own OSC scanner.
	}
}

func (e *Emulator) kittySetFlags(flags, mode int) {
	switch mode {
	case 2:
		e.scr.kittyFlags |= flags
	case 3:
		e.scr.kittyFlags &^= flags
	default:
		e.scr.kittyFlags = flags
	}
	e.scr.kittyFlags &= 31
}

func (e *Emulator) kittyPush(flags int) {
	e.scr.kittyStack = append(e.scr.kittyStack, e.scr.kittyFlags)
	if len(e.scr.kittyStack) > 32 {
		e.scr.kittyStack = e.scr.kittyStack[len(e.scr.kittyStack)-32:]
	}
	if flags > 0 {
		e.scr.kittyFlags = flags & 31
	}
}

func (e *Emulator) kittyPop(n int) {
	if n <= 0 {
		n = 1
	}
	for i := 0; i < n && len(e.scr.kittyStack) > 0; i++ {
		e.scr.kittyFlags = e.scr.kittyStack[len(e.scr.kittyStack)-1]
		e.scr.kittyStack = e.scr.kittyStack[:len(e.scr.kittyStack)-1]
	}
}

func (e *Emulator) softReset() {
	e.m = modes{autowrap: true, cursorVisible: true}
	e.scr.cur.Style = Style{}
	e.scr.cur.CursorStyle = 0
	e.scr.cur.Charset = e.g[0]
	e.scr.scrollTop, e.scr.scrollBottom = 0, e.scr.h
	e.scr.cur.pendingWrap = false
	e.link = Link{}
	e.scr.kittyFlags = 0
	e.scr.kittyStack = nil
}

func (e *Emulator) reportWindowSize(params []int) {
	p := 0
	if len(params) > 0 {
		p = params[0]
	}
	reply := func(answer byte, height, width int) {
		e.reply("\x1b[" + string(answer) + ";" + strconv.Itoa(height) + ";" + strconv.Itoa(width) + "t")
	}
	switch p {
	case 18:
		reply('8', e.scr.h, e.scr.w)
	case 19:
		reply('9', e.scr.h, e.scr.w)
	case 14, 15:
		if e.cellPixelsW <= 0 || e.cellPixelsH <= 0 {
			return
		}
		answer := byte('4')
		if p == 15 {
			answer = '5'
		}
		reply(answer, e.scr.h*e.cellPixelsH, e.scr.w*e.cellPixelsW)
	case 16:
		if e.cellPixelsW <= 0 || e.cellPixelsH <= 0 {
			return
		}
		reply('6', e.cellPixelsH, e.cellPixelsW)
	}
}

func (e *Emulator) handleCSI(body []byte, final byte) {
	priv := byte(0)
	if len(body) > 0 && (body[0] == '?' || body[0] == '>' || body[0] == '=' || body[0] == '!' || body[0] == '<') {
		priv = body[0]
		body = body[1:]
	}
	inter := ""
	for len(body) > 0 && body[len(body)-1] >= 0x20 && body[len(body)-1] <= 0x2f {
		inter = string(body[len(body)-1]) + inter
		body = body[:len(body)-1]
	}
	params := parseParams(body)
	p := func(i, def int) int {
		if i < len(params) && params[i] > 0 {
			return params[i]
		}
		return def
	}

	switch final {
	case 'A':
		e.scr.moveBy(0, -p(0, 1))
	case 'B', 'e':
		e.scr.moveBy(0, p(0, 1))
	case 'C', 'a':
		e.scr.moveBy(p(0, 1), 0)
	case 'D':
		e.scr.moveBy(-p(0, 1), 0)
	case 'E':
		e.scr.moveBy(0, p(0, 1))
		e.scr.carriageReturn()
	case 'F':
		e.scr.moveBy(0, -p(0, 1))
		e.scr.carriageReturn()
	case 'G', '`':
		e.scr.moveTo(p(0, 1)-1, e.scr.cur.Y, false)
	case 'd':
		e.scr.moveTo(e.scr.cur.X, p(0, 1)-1, e.m.origin)
	case 'H', 'f':
		e.scr.moveTo(p(1, 1)-1, p(0, 1)-1, e.m.origin)
	case 'I':
		for i := 0; i < p(0, 1); i++ {
			e.scr.tab()
		}
	case 'Z':
		for i := 0; i < p(0, 1); i++ {
			e.scr.backTab()
		}
	case 'b':
		if e.scr.lastRune != 0 {
			for i := 0; i < p(0, 1); i++ {
				e.printRune(e.scr.lastRune)
			}
		}
	case 'g':
		switch p(0, 0) {
		case 0:
			e.scr.clearTabs(false)
		case 3:
			e.scr.clearTabs(true)
		}
	case 'J':
		e.scr.eraseInDisplay(p(0, 0))
	case 'K':
		e.scr.eraseInLine(p(0, 0))
	case 'X':
		e.scr.eraseChars(p(0, 1))
	case '@':
		e.scr.insertCells(p(0, 1))
	case 'P':
		e.scr.deleteCells(p(0, 1))
	case 'L':
		e.scr.insertLines(p(0, 1))
	case 'M':
		e.scr.deleteLines(p(0, 1))
	case 'S':
		e.scr.scrollUp(p(0, 1))
	case 'T':
		e.scr.scrollDown(p(0, 1))
	case 't':
		e.reportWindowSize(params)
	case 'r':
		top := p(0, 1) - 1
		bottom := p(1, e.scr.h)
		e.scr.setMargins(top, bottom)
		if e.m.origin {
			e.scr.cur.Y = e.scr.scrollTop
		} else {
			e.scr.cur.Y = 0
		}
		e.scr.cur.X = 0
	case 's':
		e.saveCursor()
	case 'u':
		switch priv {
		case '?':
			e.reply("\x1b[?" + strconv.Itoa(e.scr.kittyFlags) + "u")
		case '>':
			e.kittyPush(paramsAt(params, 0))
		case '<':
			e.kittyPop(p(0, 1))
		case '=':
			e.kittySetFlags(paramsAt(params, 0), paramsAt(params, 1))
		default:
			e.restoreCursor()
		}
	case 'h', 'l':
		on := final == 'h'
		if priv == '?' {
			for _, mode := range params {
				e.setPrivateMode(mode, on)
			}
		} else if priv == 0 {
			for _, mode := range params {
				switch mode {
				case 4:
					e.m.insert = on
				case 20:
					e.m.newline = on
				}
			}
		}
	case 'm':
		// SGR is an un-prefixed CSI sequence. Claude Code and other
		// terminals also use CSI > 4 m for xterm modifyOtherKeys; stripping
		// the private marker and treating its parameters as SGR turned the
		// whole pen underlined (and left it that way after Claude exited).
		if priv == 0 {
			e.applySGR(body)
		}
	case 'n':
		e.deviceStatus(params, priv)
	case 'c':
		if priv == '>' {
			e.reply("\x1b[>1;10;0c")
		} else {
			e.reply("\x1b[?62;22c")
		}
	case 'q':
		switch {
		case inter == " ":
			style := p(0, 0)
			if style < 0 || style > 6 {
				style = 0
			}
			e.scr.cur.CursorStyle = style
		case priv == '>':
			e.reply("\x1bP>|Fletra\x1b\\")
		}
	case 'p':
		switch {
		case priv == '!':
			e.softReset()
		case inter == "$" && priv == '?' && len(params) > 0:
			e.reportMode(params[0])
		}
	}
}

func paramsAt(params []int, i int) int {
	if i >= 0 && i < len(params) {
		return max(params[i], 0)
	}
	return 0
}

func (e *Emulator) reportMode(mode int) {
	set := 2
	switch mode {
	case 4:
		if e.m.insert {
			set = 1
		}
	case 6:
		if e.m.origin {
			set = 1
		}
	case 7:
		if e.m.autowrap {
			set = 1
		}
	case 25:
		if e.m.cursorVisible {
			set = 1
		}
	case 5:
		if e.m.reverse {
			set = 1
		}
	case 47, 1047, 1049:
		if e.scr == e.alt {
			set = 1
		}
	case 2004:
		// The host owns bracketed paste; report unsupported rather than lie.
		set = 0
	case 80:
		if e.m.sixelScroll {
			set = 1
		}
	case 9001:
		if e.m.win32Input {
			set = 1
		}
	}
	e.reply("\x1b[?" + strconv.Itoa(mode) + ";" + strconv.Itoa(set) + "$y")
}

func (e *Emulator) deviceStatus(params []int, priv byte) {
	n := 0
	if len(params) > 0 {
		n = params[0]
	}
	switch n {
	case 5:
		e.reply("\x1b[0n")
	case 6:
		x, y := e.scr.cur.X+1, e.scr.cur.Y+1
		if priv == '?' {
			e.reply("\x1b[?" + strconv.Itoa(x) + ";" + strconv.Itoa(y) + "R")
		} else {
			e.reply("\x1b[" + strconv.Itoa(x) + ";" + strconv.Itoa(y) + "R")
		}
	}
}

func parseParams(body []byte) []int {
	if len(body) == 0 {
		return nil
	}
	parts := bytes.Split(body, []byte(";"))
	out := make([]int, 0, len(parts))
	for _, part := range parts {
		if len(part) == 0 {
			out = append(out, 0)
			continue
		}
		// Colon sub-parameters are parsed as their first number here; SGR
		// parses the raw body itself.
		if i := bytes.IndexByte(part, ':'); i >= 0 {
			part = part[:i]
		}
		v, _ := strconv.Atoi(string(part))
		out = append(out, v)
	}
	return out
}
