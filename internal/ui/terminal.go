package ui

import (
	"context"
	"image/color"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/inputqueue"
	"github.com/wuhen8/fletra/internal/secretmask"
	"github.com/wuhen8/fletra/internal/term"
	"github.com/wuhen8/fletra/internal/termosc"
)

const (
	termCols = 100
	termRows = 32
)

// inputPointerMove and inputScroll are the terminal's own input kinds: MyGo
// 1.0 reports those as ui.PointerEvent and ui.ScrollEvent, and the terminal
// folds them back into the one switch that handles its input.
const (
	inputPointerMove = ui.InputKind(200 + iota)
	inputScroll
)

type termPos struct {
	line int
	x    int
}

type termSelection struct {
	active   bool
	dragging bool
	block    bool
	anchor   termPos
	focus    termPos
	// pointerRow/pointerCol keep the mouse position in screen cells so the
	// selection endpoint can follow a viewport scrolled by the wheel or by
	// edge auto-scroll. edge is -1 above, +1 below, 0 inside the canvas.
	pointerRow int
	pointerCol int
	edge       int
	edgeDist   float32
}

type termGeom struct {
	cellW, cellH float32
	// offX/offY are absolute window coordinates used by the painter.
	offX, offY float32
	// localX/localY are the same origin relative to the terminal canvas,
	// which is the coordinate space of pointer events.
	localX, localY float32
	cols, rows     int
	history        int
	scroll         int
}

// termWriter is the byte/PTY side of a terminal. It is either a remote SSH
// Shell or a localshell.LocalShell.
type termWriter interface {
	Write([]byte) error
	Resize(cols, rows int) error
}

// termRemoteModes mirrors the DEC private modes that decide where a wheel
// notch belongs. The VT emulator accepts them but does not expose them, and a
// terminal has to know them before it can tell a full-screen program's own
// scrolling apart from its local scrollback.
type termRemoteModes struct {
	appCursor   bool
	mouseX10    bool
	mouseNormal bool
	mouseButton bool
	mouseAny    bool
	sgr         bool
	urxvt       bool
	utf8Mouse   bool
	bracketed   bool
	win32       bool
	focus       bool
	altScroll   bool
	seq         []byte
}

func (m *termRemoteModes) reset() {
	// xterm's alternateScroll is on by default; DECSET 1007 only exists to
	// turn it off again. Application cursor keys are off until DECSET 1.
	*m = termRemoteModes{altScroll: true}
}

func (m *termRemoteModes) reporting() bool {
	return m.mouseX10 || m.mouseNormal || m.mouseButton || m.mouseAny
}

// scan consumes terminal output and records the private-mode changes in it.
// Escape sequences can be split across reads, so an unfinished sequence is
// kept for the next call.
func (m *termRemoteModes) scan(p []byte) {
	for _, b := range p {
		switch len(m.seq) {
		case 0:
			if b == 0x1b {
				m.seq = append(m.seq, b)
			}
		case 1:
			if b == '[' {
				m.seq = append(m.seq, b)
			} else {
				m.seq = m.seq[:0]
			}
		default:
			m.seq = append(m.seq, b)
			if b >= 0x40 && b <= 0x7e {
				m.apply(m.seq)
				m.seq = m.seq[:0]
			} else if len(m.seq) > 64 {
				m.seq = m.seq[:0]
			}
		}
	}
}

func (m *termRemoteModes) apply(seq []byte) {
	if len(seq) < 4 || seq[1] != '[' || seq[2] != '?' {
		return
	}
	on := seq[len(seq)-1] == 'h'
	if !on && seq[len(seq)-1] != 'l' {
		return
	}
	for _, field := range strings.Split(string(seq[3:len(seq)-1]), ";") {
		n, err := strconv.Atoi(field)
		if err != nil {
			continue
		}
		switch n {
		case 1:
			m.appCursor = on
		case 9:
			m.mouseX10 = on
		case 1000:
			m.mouseNormal = on
		case 1002:
			m.mouseButton = on
		case 1004:
			m.focus = on
		case 1003:
			m.mouseAny = on
		case 1006:
			m.sgr = on
		case 1005:
			m.utf8Mouse = on
		case 1015:
			m.urxvt = on
		case 2004:
			m.bracketed = on
		case 9001:
			m.win32 = on
		case 1007:
			m.altScroll = on
		}
	}
}

// termState is one terminal (SSH or local). The emulator owns the visible
// screen; bytes are written to it only on the UI thread so drawing never races
// with the shell's read loop.
type termState struct {
	shell      termWriter
	emu        *term.Emulator
	err        string
	connecting atomic.Bool
	wantFocus  bool
	connKey    string
	connInfo   ConnectResult

	// attempt invalidates callbacks from a connection that was cancelled,
	// closed or replaced by a reconnect. cancel stops the in-flight dial.
	attempt   atomic.Uint64
	attemptMu sync.Mutex
	// attemptSettled is set when the latest connection attempt has finished
	// applying its UI state. Windowless tests use it to avoid reading fields
	// while the attempt goroutine is still writing them.
	attemptSettled atomic.Bool
	cancel         context.CancelFunc

	scroll      int
	scrollAccum float64
	lastHistory int
	lastDropped uint64
	modes       termRemoteModes
	osc         termosc.Scanner
	// input serializes bytes written to the shell off the UI thread. A SSH or
	// PTY write blocks when the peer stops reading, so the key handler only
	// enqueues.
	input           inputqueue.Queue
	title           string
	cwd             string
	progressState   int
	progressPct     int
	prompts         []termPromptMark
	lastCommandExit int
	kittySent       bool
	onClipboard     func(string)
	onNotify        func(string)
	onNotifyMeta    func(termNotification)
	// onBacklog surfaces a jammed input queue: the bytes were dropped, and a
	// silent drop looks like a dead keyboard.
	onBacklog     func(error)
	notePending   []kittyNote
	images        map[uint32]*ui.Bitmap
	imageFrames   map[uint32]int
	imageVersions map[uint32]uint64

	frameRows       []*ui.Canvas
	frameDirty      []bool
	frameForceDirty bool
	frameDrawnAt    time.Time
	frameLastUsed   time.Time
	frameScale      float32
	frameRowPixW    int
	frameRowPixH    int
	frameValid      bool
	frameSnapshot   term.Snapshot
	frameScroll     int
	frameHistory    int
	frameAlt        bool
	frameSelection  termSelection
	frameSearch     bool
	frameSearchKey  string
	frameAppearance terminalAppearance
	frameReverse    bool
	onCwd           func(string)
	syncBuf         []byte
	syncAt          time.Time
	mouseDown       bool
	mouseButton     int
	search          termSearchState
	sel             termSelection
	selDragGen      uint64
	barDrag         bool
	barTrack        ui.Rect
	lastFocus       bool
	focusKnown      bool
	selScrollSeq    uint64
	selScrollTimer  bool
	geom            termGeom
	caret           ui.Rect
	defaultsSet     bool
	defaultFG       s.Color
	defaultBG       s.Color
	defaultCursor   s.Color
	handle          ui.Element

	sizeMu     sync.Mutex
	cols, rows int
	sentCols   int
	sentRows   int

	resizeMu      sync.Mutex
	resizePending bool
	resizeCols    int
	resizeRows    int
	resizeWake    chan struct{}

	// closed stops the per-terminal workers (resize pump and reply pump) when
	// the terminal is dropped for good. Without it every closed tab left two
	// goroutines and its emulator scrollback behind.
	closed    chan struct{}
	closeOnce sync.Once

	mu      sync.Mutex
	ready   bool
	pending []byte

	replyMu  sync.Mutex
	replyEmu *term.Emulator
	replyBuf []byte

	maskMu     sync.Mutex
	outputMask secretmask.Masker

	// Output tail and one optional prompt wait. Both are fed from the PTY
	// read callback, so an expect step can see output that arrived before it
	// was armed.
	outMu       sync.Mutex
	outTail     []byte
	waitCh      chan struct{}
	waitPattern string
}

func newTermState(scrollback ...int) *termState {
	ts := &termState{
		emu:        term.NewEmulator(termCols, termRows),
		cols:       termCols,
		rows:       termRows,
		caret:      ui.Rect{W: 8, H: 18},
		resizeWake: make(chan struct{}, 1),
		closed:     make(chan struct{}),
	}
	if len(scrollback) > 0 && scrollback[0] > 0 {
		ts.emu.SetScrollbackSize(scrollback[0])
	}
	ts.lastDropped = ts.emu.HistoryDropped()
	// Start draining the emulator's reply pipe immediately. The pipe used by
	// vt is synchronous: a terminal query blocks Write until somebody reads
	// the answer. Starting only after the shell is attached can deadlock the
	// UI thread on vim's first cursor-position query.
	ts.modes.reset()
	// A bell is a terminal control, not a user-facing status message. Keep it
	// silent instead of turning every readline tab-completion into a toast.
	ts.emu.SetCallbacks(term.Callbacks{})
	ts.startReplies()
	go ts.resizeLoop()
	return ts
}

func (ts *termState) startAttempt(cancel context.CancelFunc) uint64 {
	n := ts.attempt.Add(1)
	ts.attemptMu.Lock()
	ts.cancel = cancel
	ts.attemptMu.Unlock()
	return n
}

func (ts *termState) clearAttemptCancel() {
	ts.attemptMu.Lock()
	ts.cancel = nil
	ts.attemptMu.Unlock()
}

func (ts *termState) invalidateAttempt() {
	ts.attempt.Add(1)
	ts.attemptMu.Lock()
	cancel := ts.cancel
	ts.cancel = nil
	ts.attemptMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (ts *termState) currentAttempt(n uint64) bool {
	return ts.attempt.Load() == n
}

func (ts *termState) reset() {
	ts.clearShell()
	// Reuse the emulator instead of replacing it. Its reply pipe is
	// synchronous and the reply pump owns the read side for the lifetime of
	// the emulator; replacing it leaves the old pump blocked and the new pipe
	// unread, which makes the first full-screen query deadlock the UI.
	if ts.emu != nil {
		ts.emu.WriteString("\x1bc") // RIS: reset screens, modes and cursor
		ts.emu.ClearScrollback()
		ts.modes.reset()
	} else {
		ts.emu = term.NewEmulator(termCols, termRows)
	}
	ts.replyMu.Lock()
	ts.replyBuf = nil
	ts.replyMu.Unlock()
	ts.startReplies()
	ts.scroll, ts.lastHistory = 0, 0
	ts.lastDropped = ts.emu.HistoryDropped()
	ts.images = nil
	ts.notePending = nil
	ts.osc.Reset()
	ts.syncBuf = nil
	ts.prompts = nil
	ts.progressState, ts.progressPct = 0, 0
	ts.mouseDown = false
	ts.barDrag = false
	ts.sel = termSelection{}
	ts.selDragGen++
	ts.selScrollSeq++
	ts.selScrollTimer = false
	ts.geom = termGeom{}
	ts.caret = ui.Rect{W: 8, H: 18}
	ts.sizeMu.Lock()
	ts.cols, ts.rows = 0, 0
	ts.sentCols, ts.sentRows = 0, 0
	ts.sizeMu.Unlock()
	ts.resizeMu.Lock()
	ts.resizePending = false
	ts.resizeMu.Unlock()
	ts.mu.Lock()
	ts.ready = false
	ts.pending = nil
	ts.mu.Unlock()
	ts.maskMu.Lock()
	ts.outputMask = secretmask.Masker{}
	ts.maskMu.Unlock()
	ts.outMu.Lock()
	ts.outTail = nil
	ts.waitCh = nil
	ts.waitPattern = ""
	ts.outMu.Unlock()
}

// accept reports whether output may be queued for the UI, or buffers it until
// the initial screen has been seeded.
func (ts *termState) accept(data []byte) bool {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if !ts.ready {
		ts.pending = append(ts.pending, data...)
		return false
	}
	return true
}

func (ts *termState) begin() []byte {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.ready = true
	pending := ts.pending
	ts.pending = nil
	return pending
}

// requestSize records the terminal grid and tells the remote PTY when it
// changes. Window drags produce a burst of sizes; one worker keeps only the
// newest pending geometry, so the remote PTY cannot receive requests out of
// order and the UI does not spawn a goroutine per frame.
func (ts *termState) requestSize(cols, rows int) {
	if cols < 1 || rows < 1 {
		return
	}
	ts.sizeMu.Lock()
	ts.cols, ts.rows = cols, rows
	if ts.shellWriter() == nil || (ts.sentCols == cols && ts.sentRows == rows) {
		ts.sizeMu.Unlock()
		return
	}
	ts.sentCols, ts.sentRows = cols, rows
	ts.sizeMu.Unlock()
	ts.resizeMu.Lock()
	ts.resizePending = true
	ts.resizeCols, ts.resizeRows = cols, rows
	ts.resizeMu.Unlock()
	select {
	case ts.resizeWake <- struct{}{}:
	default:
	}
}

func (ts *termState) resizeLoop() {
	for {
		select {
		case <-ts.closed:
			return
		case <-ts.resizeWake:
		}
		for {
			ts.resizeMu.Lock()
			if !ts.resizePending {
				ts.resizeMu.Unlock()
				break
			}
			cols, rows := ts.resizeCols, ts.resizeRows
			ts.resizePending = false
			ts.resizeMu.Unlock()
			if sh := ts.shellWriter(); sh != nil {
				_ = sh.Resize(cols, rows)
			}
		}
	}
}

// close releases everything a dropped terminal still owns: queued input, the
// reply pump (released through the emulator), the resize worker and the cached
// row bitmaps. It is safe to call more than once.
func (ts *termState) close() {
	if ts == nil {
		return
	}
	ts.closeOnce.Do(func() {
		close(ts.closed)
		ts.clearShell()
		ts.input.Reset()
		if ts.emu != nil {
			ts.emu.Close()
		}
		ts.releaseFrameCache()
	})
}

// termColor converts an emulator color to the UI palette. A nil color means
// the terminal's default.
func uiColorRGBA(c s.Color) color.RGBA {
	return color.RGBA{R: c.R, G: c.G, B: c.B, A: 0xff}
}

func termColor(c color.Color, fallback s.Color) s.Color {
	if c == nil {
		return fallback
	}
	r, g, b, _ := c.RGBA()
	return s.RGB(uint8(r>>8), uint8(g>>8), uint8(b>>8))
}

// termCellColors resolves a cell's foreground and background, including
// reverse video. Reverse video swaps the colors; when a side has no explicit
// color it must fall back to the opposite terminal default, otherwise white
// text ends up painted on the white background (nano's shortcut bar does
// exactly this with reverse video and no explicit colors).
func termCellColors(style term.Style, defaultFG, defaultBG s.Color) (text, background s.Color) {
	fg, bg := style.Fg, style.Bg
	fgFallback, bgFallback := defaultFG, defaultBG
	if style.Attrs&term.AttrReverse != 0 {
		fg, bg = bg, fg
		fgFallback, bgFallback = defaultBG, defaultFG
	}
	return termColor(fg, fgFallback), termColor(bg, bgFallback)
}

func termCellAt(emu *term.Emulator, history, line, x int) *term.Cell {
	if line < history {
		return emu.ScrollbackCellAt(x, line)
	}
	return emu.CellAt(x, line-history)
}

func (ts *termState) selectionBounds() (termPos, termPos, bool) {
	if !ts.sel.active {
		return termPos{}, termPos{}, false
	}
	a, b := ts.sel.anchor, ts.sel.focus
	if a.line > b.line || (a.line == b.line && a.x > b.x) {
		a, b = b, a
	}
	// A double-width character owns two cells; its second cell is an empty
	// placeholder. Snapping both ends to the leading cell keeps the painted
	// highlight and copied text on the character the pointer really hit.
	a.x = ts.cellStart(a.line, a.x, ts.geom.history)
	b.x = ts.cellStart(b.line, b.x, ts.geom.history)
	return a, b, true
}

// cellStart returns the first cell of the grapheme covering x. UTF-8 wide
// characters store their content in the first cell and a zero-width
// placeholder in the next, so selecting the placeholder must include the
// whole character.
func (ts *termState) cellStart(line, x, history int) int {
	if ts.emu == nil || x <= 0 {
		return max(x, 0)
	}
	cell := termCellAt(ts.emu, history, line, x)
	if cell == nil || cell.Width != 0 {
		return x
	}
	for start := x - 1; start >= 0; start-- {
		wide := termCellAt(ts.emu, history, line, start)
		if wide != nil && wide.Width > 1 && start+wide.Width > x {
			return start
		}
	}
	return x
}

func (ts *termState) selected(line, x int) bool {
	if ts.sel.block && ts.sel.active {
		a, f := ts.sel.anchor, ts.sel.focus
		x0, x1 := a.x, f.x
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		l0, l1 := a.line, f.line
		if l0 > l1 {
			l0, l1 = l1, l0
		}
		return line >= l0 && line <= l1 && x >= x0 && x <= x1
	}
	a, b, ok := ts.selectionBounds()
	if !ok || line < a.line || line > b.line {
		return false
	}
	if line == a.line && x < a.x {
		return false
	}
	if line == b.line && x > b.x {
		return false
	}
	return true
}

func (ts *termState) textRange(a, b termPos, history, cols int) string {
	if cols < 1 {
		return ""
	}
	if a.line > b.line || (a.line == b.line && a.x > b.x) {
		a, b = b, a
	}
	var out strings.Builder
	for line := a.line; line <= b.line; line++ {
		start, end := 0, cols-1
		if line == a.line {
			start = a.x
		}
		if line == b.line {
			end = b.x
		}
		if start < 0 {
			start = 0
		}
		if end >= cols {
			end = cols - 1
		}
		var sb strings.Builder
		for x := start; x <= end; {
			cell := termCellAt(ts.emu, history, line, x)
			w := 1
			if cell != nil {
				if cell.Width > 1 {
					w = cell.Width
				}
				if cell.Content != "" {
					sb.WriteString(cell.Content)
				} else {
					sb.WriteByte(' ')
				}
			} else {
				sb.WriteByte(' ')
			}
			x += w
		}
		out.WriteString(strings.TrimRight(sb.String(), " "))
		if line == b.line {
			break
		}
		// A visual wrap has no newline in the source text. Only lines whose
		// last written cell reaches the right edge are treated as wrapped;
		// short real lines keep their newline.
		if !ts.lineFillsTerminal(line, start, end, history, cols) {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func (ts *termState) selectionText() string {
	// Refresh the scrollback boundary first: output may have arrived since the
	// last paint, and a stale history offset reads live-screen rows as history.
	if ts.emu == nil {
		return ""
	}
	ts.syncScrollback()
	a, b, ok := ts.selectionBounds()
	if !ok {
		return ""
	}
	cols := ts.geom.cols
	if cols < 1 {
		cols = ts.emu.Width()
	}
	if ts.sel.block {
		return ts.blockText(ts.sel.anchor, ts.sel.focus, ts.geom.history, cols)
	}
	return ts.textRange(a, b, ts.geom.history, cols)
}

// blockText copies a rectangle: every row contributes the same column span,
// the way Alt+drag works in xterm and iTerm2.
func (ts *termState) blockText(a, b termPos, history, cols int) string {
	x0, x1 := a.x, b.x
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	l0, l1 := a.line, b.line
	if l0 > l1 {
		l0, l1 = l1, l0
	}
	if x0 < 0 {
		x0 = 0
	}
	if x1 >= cols {
		x1 = cols - 1
	}
	var lines []string
	for line := l0; line <= l1; line++ {
		var sb strings.Builder
		for x := x0; x <= x1 && x < cols; {
			cell := termCellAt(ts.emu, history, line, x)
			w := 1
			if cell != nil {
				if cell.Width > 1 {
					w = cell.Width
				}
				if cell.Content != "" {
					sb.WriteString(cell.Content)
				} else {
					sb.WriteByte(' ')
				}
			} else {
				sb.WriteByte(' ')
			}
			x += w
		}
		lines = append(lines, strings.TrimRight(sb.String(), " "))
	}
	return strings.Join(lines, "\n")
}

// fullText copies the whole scrollback plus the live screen. Right-click copy
// and Ctrl+C without a selection use it so a log longer than one screen is not
// silently truncated to the visible viewport.
func (ts *termState) fullText() string {
	if ts.emu == nil {
		return ""
	}
	cols, rows := ts.emu.Width(), ts.emu.Height()
	history := ts.screenHistory()
	if cols < 1 || rows < 1 {
		return ""
	}
	a := termPos{line: 0, x: 0}
	b := termPos{line: history + rows - 1, x: cols - 1}
	text := ts.textRange(a, b, history, cols)
	return strings.TrimRight(text, "\n")
}

// hasText reports whether the terminal has anything copyable, including
// scrollback that is no longer visible on screen.
func (ts *termState) hasText() bool {
	if ts.emu == nil {
		return false
	}
	return ts.screenHistory() > 0 || strings.TrimSpace(ts.emu.String()) != ""
}

// lineFillsTerminal reports whether the row is a continuation of the previous
// row. The VT core records an exact wrapped flag per row, so a line that
// happens to fill the last column without wrapping keeps its newline.
func (ts *termState) lineFillsTerminal(line, start, end, history, cols int) bool {
	if cols < 1 || end < cols-1 {
		return false
	}
	if line < history {
		return ts.emu.ScrollbackWrapped(line)
	}
	return ts.emu.LineWrapped(line - history)
}
