package ui

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/term"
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
	osc         termOSCScanner
	// input serializes bytes written to the shell off the UI thread. A SSH or
	// PTY write blocks when the peer stops reading, so the key handler only
	// enqueues.
	input           terminalInputQueue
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
	outputMask secretOutputMasker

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
	ts.osc.reset()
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
	ts.outputMask = secretOutputMasker{}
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
		ts.input.reset()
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

func (ts *termState) bitmapFor(id uint32) *ui.Bitmap {
	if ts.emu == nil {
		return nil
	}
	img := ts.emu.Image(id)
	if img == nil || img.Source == nil {
		return nil
	}
	now := time.Now()
	frame := img.FrameNumber(now)
	if bmp, ok := ts.images[id]; ok && ts.imageFrames[id] == frame && ts.imageVersions[id] == img.Version {
		return bmp
	}
	if ts.images == nil || len(ts.images) > 64 {
		ts.images = map[uint32]*ui.Bitmap{}
		ts.imageFrames = map[uint32]int{}
		ts.imageVersions = map[uint32]uint64{}
	}
	if ts.imageFrames == nil {
		ts.imageFrames = map[uint32]int{}
	}
	if ts.imageVersions == nil {
		ts.imageVersions = map[uint32]uint64{}
	}
	bmp := ui.NewBitmap(img.FrameAt(now))
	ts.images[id] = bmp
	ts.imageFrames[id] = frame
	ts.imageVersions[id] = img.Version
	return bmp
}

// invalidateFrame forces the next draw to repaint every cached row. The row
// canvases outlive the window's GPU surface, so after the window returns from
// being hidden, occluded or switched away, their textures may no longer hold
// the pixels they held when frameValid was set.
func (ts *termState) invalidateFrame() {
	if ts != nil {
		ts.frameForceDirty = true
	}
}

// frameCacheBytes estimates the pixel memory held by the row canvases. It is
// the terminal's visible bitmap once, not an extra copy per row.
func (ts *termState) frameCacheBytes() int64 {
	if ts == nil || len(ts.frameRows) == 0 || ts.frameRowPixW <= 0 || ts.frameRowPixH <= 0 {
		return 0
	}
	return int64(ts.frameRowPixW) * int64(ts.frameRowPixH) * 4 * int64(len(ts.frameRows))
}

// releaseFrameCache frees the row canvases of a terminal that is no longer
// visible. The next activation rebuilds them from the emulator snapshot; the
// emulator and scrollback are untouched.
func (ts *termState) releaseFrameCache() {
	if ts == nil {
		return
	}
	ts.frameRows = nil
	ts.frameDirty = nil
	ts.frameValid = false
	ts.frameForceDirty = false
	ts.frameSnapshot = term.Snapshot{}
	ts.frameDrawnAt = time.Time{}
}

// rotateTerminalRows moves the row canvases with a viewport shift. A
// positive shift shows later lines: the first rows leave and the last rows
// enter. Reversing three ranges rotates in place, so a wheel event allocates
// nothing.
func rotateTerminalRows(rows []*ui.Canvas, shift int) {
	n := len(rows)
	if n < 2 || shift == 0 {
		return
	}
	if shift >= n || shift <= -n {
		for i := range rows {
			rows[i] = nil
		}
		return
	}
	if shift < 0 {
		shift += n
	}
	reverse := func(a []*ui.Canvas) {
		for i, j := 0, len(a)-1; i < j; i, j = i+1, j-1 {
			a[i], a[j] = a[j], a[i]
		}
	}
	reverse(rows[:shift])
	reverse(rows[shift:])
	reverse(rows)
}

// paintTerminalRow paints one row into a row canvas. Coordinates are canvas
// pixels: the caller passes a device-scaled cell grid so retina text stays
// sharp when the canvas is composited back into the window.
func paintTerminalRow(p *ui.Painter, ts *termState, appearance terminalAppearance, line, history, cols int, cellW, cellH, fontSize, probeH float32, fg, bg, selBg s.Color) {
	p.Fill(ui.Rect{W: float32(cols) * cellW, H: cellH}, bg, 0)

	// Backgrounds.
	runStart, runColor := -1, s.Color{}
	flushBg := func(end int) {
		if runStart >= 0 && end > runStart {
			p.Fill(ui.Rect{
				X: float32(runStart) * cellW,
				Y: 0,
				W: float32(end-runStart) * cellW,
				H: cellH,
			}, runColor, 0)
		}
		runStart = -1
	}
	for x := 0; x < cols; {
		cell := termCellAt(ts.emu, history, line, x)
		w := 1
		var c s.Color
		if cell != nil {
			if cell.Width > 1 {
				w = cell.Width
			}
			_, c = termCellColors(cell.Style, fg, bg)
		}
		if ts.selected(line, x) {
			c = selBg
		}
		if hit, selected := ts.searchAt(line, x); hit {
			if selected {
				c = searchSelectedBg
			} else {
				c = searchBg
			}
		}
		if c == bg {
			flushBg(x)
		} else if runStart < 0 {
			runStart, runColor = x, c
		} else if c != runColor {
			flushBg(x)
			runStart, runColor = x, c
		}
		x += w
	}
	flushBg(cols)

	// Text.
	type spanKey struct {
		fg        s.Color
		bold      bool
		italic    bool
		underline bool
		strike    bool
	}
	type run struct {
		x     int
		text  string
		key   spanKey
		style s.Attr
	}
	var runs []run
	var cur *run
	flush := func() {
		if cur != nil && cur.text != "" {
			runs = append(runs, *cur)
		}
		cur = nil
	}
	for x := 0; x < cols; {
		cell := termCellAt(ts.emu, history, line, x)
		w := 1
		text := " "
		key := spanKey{fg: fg}
		if cell != nil {
			if cell.Width > 1 {
				w = cell.Width
			}
			if cell.Content != "" {
				text = cell.Content
			}
			cellFG, _ := termCellColors(cell.Style, fg, bg)
			key.fg = cellFG
			if _, selected := ts.searchAt(line, x); selected {
				key.fg = searchSelectedFg
			}
			key.bold = cell.Style.Attrs&term.AttrBold != 0
			key.italic = cell.Style.Attrs&term.AttrItalic != 0
			key.underline = cell.Style.Underline != 0
			key.strike = cell.Style.Attrs&term.AttrStrikethrough != 0
		}
		if cell != nil && term.IsPlaceholder(cell.Content) {
			flush()
			x += w
			continue
		}
		if cur != nil && cur.key != key {
			flush()
		}
		if w > 1 {
			flush()
			runs = append(runs, run{x: x, text: text, key: key,
				style: termSpanStyle(appearance.font, fontSize, key)})
			x += w
			continue
		}
		if cur == nil {
			cur = &run{x: x, key: key, style: termSpanStyle(appearance.font, fontSize, key)}
		}
		cur.text += text
		x += w
	}
	flush()
	textY := (cellH - probeH) / 2
	for _, rn := range runs {
		p.RichText(float32(rn.x)*cellW, textY, 0, ui.Span{Text: rn.text, Style: rn.style})
	}
}

// termSpanStyle is the look of one run of a terminal row: the appearance's
// font at that size, the run's color, and the cell's bold, italic, underline
// and strike through.
func termSpanStyle(font string, size float32, key struct {
	fg        s.Color
	bold      bool
	italic    bool
	underline bool
	strike    bool
}) s.Attr {
	attrs := []s.Attr{s.Font(font), s.FontSize(size), s.TextColor(key.fg)}
	if key.bold {
		attrs = append(attrs, s.FontWeight(s.Bold))
	}
	if key.italic {
		attrs = append(attrs, s.Italic(true))
	}
	if key.underline {
		attrs = append(attrs, s.Underline(true))
	}
	if key.strike {
		attrs = append(attrs, s.Strikethrough(true))
	}
	return s.Of(attrs...)
}

// drawTerminal paints the VT screen into r with a monospaced cell grid. The
// grid follows the window: the emulator and the remote PTY are resized to the
// columns and rows that fit. Scrollback lines are shown above the live screen
// when ts.scroll is non-zero.
// drawTerminalLocked serializes painting with windowless updates. A real
// window paints on the UI thread, but tests and screenshots render from the
// test goroutine while a local shell can still deliver output through
// desk.update.
func (d *desk) drawTerminalLocked(p *ui.Painter, r ui.Rect, ts *termState, focused bool) {
	d.uiMu.Lock()
	defer d.uiMu.Unlock()
	drawTerminal(p, r, ts, focused, d.terminalAppearance())
}

func drawTerminal(p *ui.Painter, r ui.Rect, ts *termState, focused bool, appearance terminalAppearance) {
	imagesChanged := false
	if ts.emu != nil {
		imagesChanged = ts.emu.PumpImages()
		if imagesChanged || ts.emu.PendingImages() || ts.emu.HasAnimations() {
			p.AnimationFrameRate(30)
		}
	}
	bg := appearance.bg
	fg := appearance.fg
	if ts.emu != nil && (!ts.defaultsSet || ts.defaultFG != appearance.fg || ts.defaultBG != appearance.bg || ts.defaultCursor != appearance.cursor) {
		ts.emu.SetDefaultColors(uiColorRGBA(appearance.fg), uiColorRGBA(appearance.bg), uiColorRGBA(appearance.cursor))
		ts.defaultsSet, ts.defaultFG, ts.defaultBG, ts.defaultCursor = true, appearance.fg, appearance.bg, appearance.cursor
	}
	if ts.emu != nil && ts.emu.ReverseVideo() {
		bg, fg = fg, bg
	}
	cursor := appearance.cursor
	selBg := appearance.selection
	p.Fill(r, bg, 0)

	ts.reportFocus(focused)

	inner := ui.Rect{X: r.X + appearance.padding, Y: r.Y + appearance.padding, W: r.W - appearance.padding*2, H: r.H - appearance.padding*2}
	if inner.W < 2 || inner.H < 2 {
		inner = r
	}
	probe := p.ShapeText("M", s.Of(s.Font(appearance.font), s.FontSize(appearance.size)), 0)
	cellW, probeH := probe.Width, probe.Height
	if cellW < 1 {
		cellW = 8
	}
	lineHeight := appearance.lineHeight
	if lineHeight < 1 {
		lineHeight = 1.22
	}
	cellH := probeH * lineHeight
	if cellH < 1 {
		cellH = 18
	}
	cols := int(inner.W / cellW)
	rows := int(inner.H / cellH)
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	ts.emu.SetCellPixels(int(cellW), int(cellH))
	if cols != ts.emu.Width() || rows != ts.emu.Height() {
		ts.resizeEmulator(cols, rows)
	}
	ts.requestSize(cols, rows)
	history := ts.syncScrollback()
	if ts.search.active && ts.search.lastLen != history+rows {
		ts.rebuildSearch()
	}
	// Anchor the grid to the left edge. Centering the sub-cell remainder
	// moved every glyph by a pixel or two whenever a docked panel changed the
	// column count; the terminal then looked like it was being squeezed from
	// the left even though its box had not moved. Left-aligned cells are also
	// what Terminal.app, iTerm2 and Motty do.
	offX := inner.X
	offY := inner.Y + (inner.H-float32(rows)*cellH)/2
	ts.geom = termGeom{
		cellW: cellW, cellH: cellH,
		offX: offX, offY: offY,
		localX: offX - r.X, localY: offY - r.Y,
		cols: cols, rows: rows, history: history, scroll: ts.scroll,
	}
	if ts.geom.offX < inner.X {
		ts.geom.offX = inner.X
		ts.geom.localX = inner.X - r.X
	}
	if ts.geom.offY < inner.Y {
		ts.geom.offY = inner.Y
		ts.geom.localY = inner.Y - r.Y
	}
	ts.caret = ui.Rect{
		X: ts.geom.localX,
		Y: ts.geom.localY + float32(rows-1)*cellH,
		W: cellW,
		H: cellH,
	}
	top := history - ts.scroll
	scale := p.Scale()
	if scale <= 0 {
		scale = 1
	}
	fontPx := appearance.size * scale
	probePx := probeH * scale
	cellWPx := cellW * scale
	cellHPx := cellH * scale
	rowPixW := int(float32(cols)*cellWPx + 0.5)
	rowPixH := int(cellHPx + 0.5)
	if rowPixW < 1 {
		rowPixW = 1
	}
	if rowPixH < 1 {
		rowPixH = 1
	}
	geometryChanged := !ts.frameValid || ts.frameScale != scale || ts.frameRowPixW != rowPixW ||
		ts.frameRowPixH != rowPixH || len(ts.frameRows) != rows
	if geometryChanged {
		ts.frameRows = make([]*ui.Canvas, rows)
	}
	selChanged := ts.sel.active != ts.frameSelection.active ||
		ts.sel.dragging != ts.frameSelection.dragging ||
		ts.sel.block != ts.frameSelection.block ||
		ts.sel.anchor != ts.frameSelection.anchor ||
		ts.sel.focus != ts.frameSelection.focus
	searchKey := ""
	if ts.search.active {
		searchKey = ts.search.query + "\x00" + strconv.Itoa(ts.search.index) + "\x00" +
			strconv.Itoa(ts.search.selectedID) + "\x00" + strconv.Itoa(len(ts.search.matches))
		if ts.search.regex {
			searchKey += "\x00re"
		}
		if ts.search.caseSensitive {
			searchKey += "\x00cs"
		}
	}
	searchChanged := ts.search.active != ts.frameSearch || searchKey != ts.frameSearchKey
	// A long gap between frames means the window was hidden or occluded. The
	// GPU may have dropped the canvases' textures in that time, so repaint the
	// rows once even if the terminal content itself did not change.
	staleFrame := !ts.frameDrawnAt.IsZero() && time.Since(ts.frameDrawnAt) > 3*time.Second
	mustFull := geometryChanged || ts.emu.IsAltScreen() != ts.frameAlt || selChanged || searchChanged ||
		appearance != ts.frameAppearance || ts.emu.ReverseVideo() != ts.frameReverse || imagesChanged ||
		ts.frameForceDirty || staleFrame
	// A wheel or scrollbar move only shifts the visible window over the
	// scrollback. The row canvases already hold their absolute buffer lines,
	// so move the pointers with the window and repaint only the rows that
	// enter at the edges. Repainting every visible row on each wheel event
	// made momentum scrolling crawl on Retina displays.
	scrollShift, scrollFull := 0, false
	if !mustFull && ts.scroll != ts.frameScroll {
		shift := (history - ts.scroll) - (ts.frameHistory - ts.frameScroll)
		if shift > -rows && shift < rows {
			scrollShift = shift
			rotateTerminalRows(ts.frameRows, shift)
		} else {
			scrollFull = true
		}
	}
	dirtyAll := mustFull || scrollFull
	if len(ts.frameDirty) != rows {
		ts.frameDirty = make([]bool, rows)
	}
	dirtyRows := ts.frameDirty
	for i := range dirtyRows {
		dirtyRows[i] = false
	}
	if scrollShift > 0 {
		for i := rows - scrollShift; i < rows; i++ {
			dirtyRows[i] = true
		}
	} else if scrollShift < 0 {
		for i := 0; i < -scrollShift; i++ {
			dirtyRows[i] = true
		}
	}
	anyDirty := dirtyAll || scrollShift != 0
	if dirtyAll {
		for i := range dirtyRows {
			dirtyRows[i] = true
		}
	} else {
		for _, d := range ts.emu.DiffMain(ts.frameSnapshot) {
			if d.Row >= 0 && d.Row < rows {
				dirtyRows[d.Row] = true
				anyDirty = true
			}
		}
	}
	for y := 0; y < rows; y++ {
		cv := ts.frameRows[y]
		if cv == nil {
			cv = ui.NewCanvas(rowPixW, rowPixH)
			ts.frameRows[y] = cv
			dirtyRows[y] = true
		}
		if !dirtyRows[y] {
			continue
		}
		anyDirty = true
		line := top + y
		cv.Draw(p, func(cp *ui.Painter) {
			paintTerminalRow(cp, ts, appearance, line, history, cols, cellWPx, cellHPx, fontPx, probePx, fg, bg, selBg)
		})
	}
	for y, cv := range ts.frameRows {
		if cv == nil {
			continue
		}
		p.ImageRegion(cv.Bitmap(),
			ui.Rect{W: float32(rowPixW), H: float32(rowPixH)},
			ui.Rect{X: ts.geom.offX, Y: ts.geom.offY + float32(y)*cellH, W: float32(cols) * cellW, H: cellH},
			ui.ImageOptions{})
	}
	ts.frameValid = true
	ts.frameForceDirty = false
	ts.frameDrawnAt = time.Now()
	ts.frameLastUsed = ts.frameDrawnAt
	ts.frameScale = scale
	ts.frameRowPixW = rowPixW
	ts.frameRowPixH = rowPixH
	if anyDirty {
		ts.frameSnapshot = ts.emu.SnapshotActive()
	}
	ts.frameScroll = ts.scroll
	ts.frameHistory = history
	ts.frameAlt = ts.emu.IsAltScreen()
	ts.frameSelection = ts.sel
	ts.frameSearch = ts.search.active
	ts.frameSearchKey = searchKey
	ts.frameAppearance = appearance
	ts.frameReverse = ts.emu.ReverseVideo()

	type imageDraw struct {
		img   *term.Image
		place term.ImagePlacement
		rect  ui.Rect
	}
	var imageDraws []imageDraw
	for _, place := range ts.emu.Placements() {
		img := ts.emu.Image(place.ImageID)
		if img == nil || img.Source == nil {
			continue
		}
		line, ok := ts.emu.ImageRow(place.LineID)
		if !ok {
			continue
		}
		y := line - top
		if y+place.HeightCells <= 0 || y >= rows {
			continue
		}
		cols := place.WidthCells
		if cols < 1 {
			cols = img.Cols
		}
		rowsN := place.HeightCells
		if rowsN < 1 {
			rowsN = img.Rows
		}
		imageDraws = append(imageDraws, imageDraw{img: img, place: place, rect: ui.Rect{
			X: ts.geom.offX + float32(place.Column)*cellW,
			Y: ts.geom.offY + float32(y)*cellH,
			W: float32(cols) * cellW,
			H: float32(rowsN) * cellH,
		}})
	}

	for _, draw := range imageDraws {
		bmp := ts.bitmapFor(draw.img.ID)
		if bmp == nil {
			continue
		}
		src := draw.place.Source
		if src.Dx() <= 0 || src.Dy() <= 0 {
			src = image.Rect(0, 0, draw.img.Width, draw.img.Height)
		}
		srcRect := ui.Rect{X: float32(src.Min.X), Y: float32(src.Min.Y), W: float32(src.Dx()), H: float32(src.Dy())}
		p.ImageRegion(bmp, srcRect, draw.rect, ui.ImageOptions{})
	}

	// Kitty Unicode placeholders: the image is not a physical placement; each
	// U+10EEEE cell names an image id (foreground colour) and a row/column
	// (combining diacritics). Draw the corresponding slice under the cell.
	type placeholderState struct {
		valid    bool
		fg       color.Color
		row, col int
		msb      int
	}
	sameColor := func(a, b color.Color) bool {
		if a == nil || b == nil {
			return a == nil && b == nil
		}
		ar, ag, ab, aa := a.RGBA()
		br, bg, bb, ba := b.RGBA()
		return ar == br && ag == bg && ab == bb && aa == ba
	}
	for y := 0; y < rows; y++ {
		prev := placeholderState{}
		for x := 0; x < cols; {
			cell := termCellAt(ts.emu, history, top+y, x)
			w := 1
			if cell != nil && cell.Width > 1 {
				w = cell.Width
			}
			if cell == nil || !term.IsPlaceholder(cell.Content) {
				prev = placeholderState{}
				x += w
				continue
			}
			row, col, msb, ok := term.PlaceholderCell(cell.Content)
			if !ok {
				x += w
				continue
			}
			id, ok := ts.emu.ImageIDForPlaceholder(cell.Style.Fg)
			if !ok || id == 0 {
				x += w
				continue
			}
			same := prev.valid && sameColor(prev.fg, cell.Style.Fg)
			if row < 0 {
				if same {
					row = prev.row
				} else {
					row = 0
				}
			}
			if col < 0 {
				if same && prev.col >= 0 {
					col = prev.col + 1
				} else {
					col = 0
				}
			}
			if msb < 0 {
				if same {
					msb = prev.msb
				} else {
					msb = 0
				}
			}
			prev = placeholderState{valid: true, fg: cell.Style.Fg, row: row, col: col, msb: msb}
			if row < 0 || col < 0 {
				x += w
				continue
			}
			full := id | uint32(msb)<<24
			img := ts.emu.ImageByProtocol(full)
			if img == nil || img.Source == nil {
				x += w
				continue
			}
			v := ts.emu.VirtualPlacementFor(full, 0)
			if v == nil || v.Columns <= 0 || v.Rows <= 0 || row >= v.Rows || col >= v.Columns {
				x += w
				continue
			}
			bmp := ts.bitmapFor(img.ID)
			if bmp == nil {
				x += w
				continue
			}
			sw := float32(img.Width) / float32(v.Columns)
			sh := float32(img.Height) / float32(v.Rows)
			src := ui.Rect{X: float32(col) * sw, Y: float32(row) * sh, W: sw, H: sh}
			dst := ui.Rect{
				X: ts.geom.offX + float32(x)*cellW,
				Y: ts.geom.offY + float32(y)*cellH,
				W: float32(w) * cellW,
				H: cellH,
			}
			p.ImageRegion(bmp, src, dst, ui.ImageOptions{})
			x += w
		}
	}

	if ts.scroll == 0 && !ts.emu.CursorHidden() {
		pos := ts.emu.CursorPosition()
		if pos.X >= 0 && pos.X < cols && pos.Y >= 0 && pos.Y < rows {
			rect := ui.Rect{
				X: ts.geom.offX + float32(pos.X)*cellW,
				Y: ts.geom.offY + float32(pos.Y)*cellH,
				W: cellW,
				H: cellH,
			}
			ts.caret = ui.Rect{
				X: rect.X - r.X, Y: rect.Y - r.Y,
				W: cellW, H: cellH,
			}
			a := float32(0.55)
			if focused {
				a = 0.8
			}
			cursorStyle := appearance.cursorStyle
			style := ts.emu.CursorStyle()
			blink := style == 1 || style == 3 || style == 5
			switch style {
			case 1, 2:
				cursorStyle = "block"
			case 3, 4:
				cursorStyle = "underline"
			case 5, 6:
				cursorStyle = "bar"
			}
			show := true
			if blink {
				p.AnimationFrameRate(2)
				show = p.Now().UnixMilli()/500%2 != 0
			}
			if show {
				switch cursorStyle {
				case "bar":
					w := cellW * 0.14
					if w < 2 {
						w = 2
					}
					p.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: w, H: rect.H}, cursor.Alpha(a), 0)
				case "underline":
					h := cellH * 0.12
					if h < 2 {
						h = 2
					}
					p.Fill(ui.Rect{X: rect.X, Y: rect.Y + rect.H - h, W: rect.W, H: h}, cursor.Alpha(a), 0)
				default:
					p.Fill(rect, cursor.Alpha(a), 0)
				}
			}
		}
	}

	// Scroll indicator.
	if ts.scroll > 0 {
		labelText := L("回看 ") + itoa(ts.scroll) + L(" 行")
		label := ui.Span{Text: labelText, Style: s.Of(s.Font(appearance.font), s.FontSize(10), s.TextColor(fg))}
		layout := p.ShapeText(labelText, label.Style, 0)
		w, h := layout.Width, layout.Height
		x := inner.X + inner.W - w - 10
		y := inner.Y + 8
		p.Fill(ui.Rect{X: x - 6, Y: y - 3, W: w + 12, H: h + 6}, fg.Alpha(0.14), 4)
		p.RichText(x, y, 0, label)
	}

	// Overlay scrollbar for the main screen's history. The alternate screen
	// has no saved lines, so it gets none.
	ts.barTrack = ui.Rect{}
	if !ts.emu.IsAltScreen() && history > 0 {
		track := ui.Rect{X: inner.X + inner.W - 5, Y: inner.Y, W: 5, H: inner.H}
		ts.barTrack = ui.Rect{X: track.X - r.X, Y: track.Y - r.Y, W: track.W, H: track.H}
		p.Fill(track, fg.Alpha(0.06), 2)
		total := history + rows
		for _, mark := range ts.prompts {
			if mark.line < 0 || mark.line >= total {
				continue
			}
			y := track.Y + track.H*float32(mark.line)/float32(total)
			p.Fill(ui.Rect{X: track.X, Y: y, W: track.W, H: 1}, fg.Alpha(0.20), 0)
		}
		thumb := scrollbarThumb(track, history, ts.scroll, rows)
		col := fg.Alpha(0.30)
		if ts.barDrag {
			col = appearance.cursor.Alpha(0.65)
		}
		p.Fill(thumb, col, 2)
	}
}

// reportFocus sends DECSET 1004 focus notifications when the terminal's
// keyboard focus changes. The UI has no window-level focus event, so this
// fires on tab and pane focus changes.
func (ts *termState) reportFocus(focused bool) {
	if ts.focusKnown && focused == ts.lastFocus {
		return
	}
	ts.focusKnown = true
	ts.lastFocus = focused
	if ts.modes.focus && ts.shellWriter() != nil {
		seq := []byte("\x1b[O")
		if focused {
			seq = []byte("\x1b[I")
		}
		_ = ts.pushInput(seq)
	}
}

// scrollbarThumb places the thumb so the top of the track is the oldest
// history and the bottom is the live screen.
func scrollbarThumb(track ui.Rect, history, scroll, rows int) ui.Rect {
	total := history + rows
	if total <= 0 {
		return track
	}
	h := track.H * float32(rows) / float32(total)
	minH := float32(18)
	if h < minH {
		h = minH
	}
	if h > track.H {
		h = track.H
	}
	frac := float32(1)
	if history > 0 {
		frac = float32(history-scroll) / float32(history)
	}
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	return ui.Rect{X: track.X, Y: track.Y + (track.H-h)*frac, W: track.W, H: h}
}

// scrollbarPress starts dragging when a click lands on the scrollbar or its
// generous hit margin.
func (ts *termState) scrollbarPress(x, y float32) bool {
	t := ts.barTrack
	if t.W <= 0 || ts.emu == nil || ts.emu.IsAltScreen() {
		return false
	}
	if x < t.X-6 || x > t.X+t.W+6 || y < t.Y || y > t.Y+t.H {
		return false
	}
	ts.barDrag = true
	ts.scrollFromBar(y)
	return true
}

func (ts *termState) scrollFromBar(y float32) {
	t := ts.barTrack
	hist := ts.screenHistory()
	if t.H <= 0 || hist <= 0 {
		return
	}
	thumb := scrollbarThumb(t, hist, ts.scroll, ts.emu.Height())
	rel := y - t.Y - thumb.H/2
	max := t.H - thumb.H
	frac := float32(1)
	if max > 0 {
		frac = rel / max
	}
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	ts.scroll = int(float32(hist)*(1-frac) + 0.5)
	if ts.scroll < 0 {
		ts.scroll = 0
	}
	if ts.scroll > hist {
		ts.scroll = hist
	}
}

// shellWriter returns the current PTY writer. Reply pumping runs on its own
// goroutine, so the field is protected instead of being read and written
// concurrently from the UI thread.
func (ts *termState) shellWriter() termWriter {
	ts.replyMu.Lock()
	defer ts.replyMu.Unlock()
	return ts.shell
}

func (ts *termState) setShell(sh termWriter) {
	ts.replyMu.Lock()
	ts.shell = sh
	pending := ts.replyBuf
	ts.replyBuf = nil
	ts.replyMu.Unlock()
	if len(pending) > 0 {
		_ = ts.pushInput(pending)
	}
}

func (ts *termState) clearShell() {
	ts.replyMu.Lock()
	ts.shell = nil
	ts.replyMu.Unlock()
	// Bytes queued for the session that just ended must not reach the next one.
	ts.input.reset()
}

// terminalInputInline writes terminal input on the calling goroutine. Only the
// package tests enable it: they assert the exact bytes an event produces right
// after the call, and a background writer would race those assertions.
var terminalInputInline = false

// pushInput queues bytes for the terminal writer. It returns immediately: the
// actual write happens on the terminal's own goroutine, so a peer that stopped
// reading can never freeze the UI thread.
func (ts *termState) pushInput(b []byte) error {
	if len(b) == 0 || ts.isClosed() {
		return nil
	}
	if terminalInputInline {
		w := ts.shellWriter()
		if w == nil {
			return nil
		}
		return w.Write(b)
	}
	w := ts.shellWriter()
	if w == nil {
		return nil
	}
	if err := ts.input.pushTo(w, b); err != nil {
		ts.noteBacklog(err)
		return err
	}
	return nil
}

// pushInputSync writes on the terminal's writer goroutine and returns the
// write error. Background runners use it so a block step fails loudly instead
// of timing out against a half-dead channel, and so bytes typed before the
// block keep their order.
func (ts *termState) pushInputSync(w termWriter, b []byte) error {
	if len(b) == 0 || w == nil || ts.isClosed() {
		return nil
	}
	if terminalInputInline {
		return w.Write(b)
	}
	if err := ts.input.pushToSync(w, b); err != nil {
		ts.noteBacklog(err)
		return err
	}
	return nil
}

// isClosed reports whether the terminal was dropped for good. A nil closed
// channel (tests building a bare termState) means "still open".
func (ts *termState) isClosed() bool {
	select {
	case <-ts.closed:
		return true
	default:
		return false
	}
}

func (ts *termState) noteBacklog(err error) {
	if err != nil && ts.onBacklog != nil {
		ts.onBacklog(err)
	}
}

// reportNotificationClick answers a kitty notification that asked for
// a=report. The protocol's click reply is OSC 99;i=<id>; with no payload.
func (ts *termState) reportNotificationClick(id string) {
	if id == "" {
		id = "0"
	}
	data := []byte("\x1b]99;i=" + id + ";\x1b\\")
	if ts.shellWriter() != nil {
		_ = ts.pushInput(data)
	}
}

// startReplies forwards the terminal emulator's answers to the program.
// A full-screen program such as vi asks the terminal for its cursor position,
// device attributes and colors before it draws; without these replies it
// waits, leaving the screen blank and ignoring the keyboard. The emulator's
// Read side is the reply stream, and the PTY's Write side takes it.
func (ts *termState) startReplies() {
	ts.replyMu.Lock()
	emu := ts.emu
	if emu == nil {
		ts.replyMu.Unlock()
		return
	}
	if ts.replyEmu != emu {
		ts.replyEmu = emu
		go ts.pumpReplies(emu)
	}
	sh := ts.shell
	pending := ts.replyBuf
	ts.replyBuf = nil
	ts.replyMu.Unlock()
	// Buffered answers are flushed right after the shell is attached, which
	// happens on the UI thread: queue them like any other input so a channel
	// whose window is already full cannot block the paint loop. Without a
	// shell the answers belong to the session that just ended and are dropped.
	if sh != nil && len(pending) > 0 {
		_ = ts.pushInput(pending)
	}
}

// pumpReplies owns the synchronous reply pipe for one emulator generation.
// A terminal may ask several questions while the shell is still connecting;
// those answers are buffered and flushed as soon as a shell is attached.
func (ts *termState) pumpReplies(emu *term.Emulator) {
	buf := make([]byte, 2048)
	for {
		n, err := emu.Read(buf)
		if n > 0 {
			data := append([]byte(nil), buf[:n]...)
			ts.replyMu.Lock()
			if ts.replyEmu != emu {
				ts.replyMu.Unlock()
				continue
			}
			sh := ts.shell
			if sh == nil {
				// Terminal replies are a few bytes each. Keep a generous
				// bound so a broken session cannot grow memory forever.
				if len(ts.replyBuf)+len(data) <= 64<<10 {
					ts.replyBuf = append(ts.replyBuf, data...)
				}
				ts.replyMu.Unlock()
				continue
			}
			ts.replyMu.Unlock()
			_ = ts.pushInput(data)
		}
		if err != nil {
			return
		}
	}
}

// inputCaret is where the platform composes text. A caret exactly on the
// top or left edge of the canvas has a zero coordinate, and GTK then treats
// the text input as inactive; keep it inside the element while the drawn
// cursor stays at the program's real position.
func (ts *termState) inputCaret() ui.Rect {
	r := ts.caret
	if r.W < 1 {
		r.W = 8
	}
	if r.H < 1 {
		r.H = 16
	}
	if r.X < 1 {
		r.X = 1
	}
	if r.Y < 1 {
		r.Y = 1
	}
	return r
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// screenHistory is the number of history lines above the current screen.
// The alternate screen keeps no history of its own; the main screen's
// scrollback belongs to whatever ran before the full-screen program. Every
// lookup that mixes history lines with screen rows has to use this instead of
// ScrollbackLen, which always reports the main screen.
func (ts *termState) screenHistory() int {
	if ts.emu == nil || ts.emu.IsAltScreen() {
		return 0
	}
	return ts.emu.ScrollbackLen()
}

// feed passes remote bytes to the emulator on the UI thread and keeps the
// private-mode mirror in step with them.
var (
	termSyncOn  = []byte("\x1b[?2026h")
	termSyncOff = []byte("\x1b[?2026l")
)

// feed applies output to the screen. Synchronized output (DECSET 2026) is
// honored by holding bytes until the matching reset, so a program that
// redraws a frame in pieces does not visibly tear. A runaway block is
// released at 512 KiB.
func (ts *termState) feed(data []byte) {
	if ts.emu == nil || len(data) == 0 {
		return
	}
	ts.osc.scan(data, ts.handleOSC)
	for len(data) > 0 {
		if ts.syncBuf != nil {
			if i := bytes.Index(data, termSyncOff); i >= 0 {
				ts.syncBuf = append(ts.syncBuf, data[:i+len(termSyncOff)]...)
				buf := ts.syncBuf
				ts.syncBuf = nil
				ts.modes.scan(buf)
				_, _ = ts.emu.Write(buf)
				data = data[i+len(termSyncOff):]
				continue
			}
			ts.syncBuf = append(ts.syncBuf, data...)
			if len(ts.syncBuf) > 512*1024 || time.Since(ts.syncAt) > time.Second {
				buf := ts.syncBuf
				ts.syncBuf = nil
				ts.modes.scan(buf)
				_, _ = ts.emu.Write(buf)
			}
			return
		}
		i := bytes.Index(data, termSyncOn)
		off := bytes.Index(data, termSyncOff)
		if i >= 0 && (off < 0 || i < off) {
			prefix := data[:i+len(termSyncOn)]
			ts.modes.scan(prefix)
			_, _ = ts.emu.Write(prefix)
			ts.syncBuf = make([]byte, 0, 256)
			ts.syncAt = time.Now()
			data = data[i+len(termSyncOn):]
			continue
		}
		ts.modes.scan(data)
		_, _ = ts.emu.Write(data)
		return
	}
}

// handleOSC routes the OSC strings the emulator leaves alone.
func (ts *termState) handleOSC(code int, payload string) {
	switch code {
	case 0, 2:
		ts.setTitle(payload)
	case 7:
		ts.setCwd(payload)
	case 9:
		ts.handleNotify(payload)
	case 777:
		ts.handleNotify777(payload)
	case 99:
		ts.handleNotify99(payload)
	case 52:
		ts.handleClipboard(payload)
	case 133:
		ts.handlePromptMark(payload)
	}
}

// wheelMouseBytes encodes one wheel notch for the remote: SGR when it asked
// for 1006, X10 otherwise. Coordinates are zero-based cells.
func wheelMouseBytes(up bool, col, row int, modes *termRemoteModes) []byte {
	button := 64
	if !up {
		button = 65
	}
	if modes != nil && modes.sgr {
		return []byte(fmt.Sprintf("\x1b[<%d;%d;%dM", button, col+1, row+1))
	}
	if modes != nil && modes.urxvt {
		return []byte(fmt.Sprintf("\x1b[%d;%d;%dM", button+32, col+1, row+1))
	}
	return []byte{0x1b, '[', 'M', byte(32 + button), byte(32 + col + 1), byte(32 + row + 1)}
}

// cellAtPoint converts a pointer position inside the terminal canvas to a
// zero-based cell, clamped to the visible grid.
func (ts *termState) cellAtPoint(x, y float32) (int, int) {
	g := ts.geom
	cols, rows := g.cols, g.rows
	if cols < 1 {
		cols = ts.cols
	}
	if rows < 1 {
		rows = ts.rows
	}
	col, row := 0, 0
	if g.cellW > 0 && g.cellH > 0 {
		col = int((x - g.localX) / g.cellW)
		row = int((y - g.localY) / g.cellH)
	}
	if col < 0 {
		col = 0
	}
	if row < 0 {
		row = 0
	}
	if cols > 0 && col >= cols {
		col = cols - 1
	}
	if rows > 0 && row >= rows {
		row = rows - 1
	}
	return col, row
}

func (d *desk) writeTerm(ts *termState, b []byte) {
	if len(b) == 0 {
		return
	}
	targets := []*termState{ts}
	if d.settings.SyncTerminalInput && d.terminalTilesActive() {
		// Sync exists only in the tiled one-screen view. Split tabs stay
		// independent; every open terminal, including local ones, receives.
		targets = targets[:0]
		for _, tab := range d.tabs {
			switch tab.Kind {
			case "host":
				if t := d.termForSession(tabSession(tab)); t != nil && t.shellWriter() != nil {
					targets = append(targets, t)
				}
			case "local":
				if ls := d.locals[tab.HostID]; ls != nil && ls.Term != nil && ls.Term.shellWriter() != nil {
					targets = append(targets, ls.Term)
				}
			}
		}
	}
	var firstErr error
	for _, t := range targets {
		if t.shellWriter() == nil {
			continue
		}
		// Typing always returns the view to the live screen, like a real
		// terminal. This also applies to synchronized targets because they
		// receive the same keystrokes.
		t.scroll = 0
		if t.emu != nil {
			t.lastHistory = t.screenHistory()
		}
		if err := t.pushInput(b); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if firstErr != nil {
		d.toastErr(L("写入终端失败：") + firstErr.Error())
	}
}

func (d *desk) copyTerminal(ts *termState) {
	d.copyTerminalText(ts)
}

func (d *desk) writeClipboard(text string) {
	if d.clipboardWrite != nil {
		d.clipboardWrite(text)
		return
	}
	mygo.Clipboard.WriteText(text)
}

func (d *desk) copyTerminalText(ts *termState) {
	hadSelection := ts.sel.active
	text := ts.selectionText()
	if text == "" {
		text = ts.fullText()
	}
	text = ts.redactTerminalText(text)
	if strings.TrimSpace(text) == "" {
		return
	}
	d.writeClipboard(text)
	if hadSelection {
		ts.sel = termSelection{}
		// The canvas paints a selection from its last frame: ask for a new
		// one right away, otherwise the highlight stays on screen until the
		// next unrelated event even though the selection is already gone.
		d.requestTerminalFrame(ts)
	}
}

func (d *desk) clearTerminal(ts *termState) {
	if ts.emu == nil {
		ts.emu = term.NewEmulator(termCols, termRows)
	}
	ts.emu.WriteString("\x1bc")
	ts.emu.ClearScrollback()
	ts.modes.reset()
	ts.replyMu.Lock()
	ts.replyBuf = nil
	ts.replyMu.Unlock()
	ts.startReplies()
	ts.scroll, ts.lastHistory = 0, 0
	ts.lastDropped = ts.emu.HistoryDropped()
	ts.images = nil
	ts.notePending = nil
	ts.osc.reset()
	ts.syncBuf = nil
	ts.prompts = nil
	ts.progressState, ts.progressPct = 0, 0
	ts.mouseDown = false
	ts.barDrag = false
	ts.sel = termSelection{}
	ts.selDragGen++
	ts.selScrollSeq++
	ts.selScrollTimer = false
}

func (d *desk) pasteTerminal(ts *termState) {
	data, err := mygo.Clipboard.Read(transfer.Text)
	if err != nil {
		d.toastErr(L("读取剪贴板失败：") + err.Error())
		return
	}
	raw, err := data.Read(transfer.Text)
	if err != nil {
		d.toastErr(L("剪贴板没有文本"))
		return
	}
	if !d.settings.SkipMultilinePasteConfirm && hasMultilinePaste(string(raw)) {
		d.openPastePrompt(ts, string(raw))
		return
	}
	d.writeTerm(ts, pasteBytes(ts, string(raw)))
}

// pasteBytes wraps text in bracketed paste markers when the program asked for
// mode 2004, so editors can tell a paste from typed keys.
func pasteBytes(ts *termState, text string) []byte {
	if ts != nil && ts.modes.bracketed {
		return []byte("\x1b[200~" + text + "\x1b[201~")
	}
	return []byte(text)
}

func (d *desk) terminalCommand(ts *termState, command string) bool {
	switch command {
	case "copy":
		d.copyTerminal(ts)
		return true
	case "paste":
		// A menu/right-click paste does write input, so it returns to the
		// live screen just like Cmd+V; copy and select-all keep the offset.
		if ts.scroll > 0 {
			ts.scroll = 0
		}
		d.pasteTerminal(ts)
		return true
	case "selectAll":
		if ts.emu != nil && ts.emu.Width() > 1 && ts.emu.Height() > 1 {
			// Select the whole buffer, not only the rows currently on screen;
			// otherwise "select all" followed by copy would silently drop logs
			// that have scrolled into the history.
			history := ts.screenHistory()
			ts.sel = termSelection{
				active: true,
				anchor: termPos{line: 0, x: 0},
				focus:  termPos{line: history + ts.emu.Height() - 1, x: ts.emu.Width() - 1},
			}
		}
		return true
	}
	return false
}

// termKeySequence maps a navigation or function key to the sequence an xterm
// expects, honoring DECCKM (application cursor keys) and the xterm modifier
// parameter: 1 + Shift + 2*Alt + 4*Ctrl.
func win32VirtualKey(ev ui.InputEvent) int {
	if vk := win32CodeVirtual(ev.Code); vk != 0 {
		return vk
	}
	k := ev.Key
	switch {
	case k >= ui.KeyA && k <= ui.KeyZ:
		return 0x41 + int(k-ui.KeyA)
	case k >= ui.Key0 && k <= ui.Key9:
		return 0x30 + int(k-ui.Key0)
	}
	switch ev.Code {
	case ui.CodeShiftLeft, ui.CodeShiftRight:
		return 0x10
	case ui.CodeControlLeft, ui.CodeControlRight:
		return 0x11
	case ui.CodeAltLeft, ui.CodeAltRight:
		return 0x12
	case ui.CodeSuperLeft, ui.CodeSuperRight:
		return 0x5B
	}
	switch k {
	case ui.KeyBackspace:
		return 8
	case ui.KeyTab:
		return 9
	case ui.KeyEnter:
		return 13
	case ui.KeyEscape:
		return 27
	case ui.KeySpace:
		return 32
	case ui.KeyPageUp:
		return 33
	case ui.KeyPageDown:
		return 34
	case ui.KeyEnd:
		return 35
	case ui.KeyHome:
		return 36
	case ui.KeyLeft:
		return 37
	case ui.KeyUp:
		return 38
	case ui.KeyRight:
		return 39
	case ui.KeyDown:
		return 40
	case ui.KeyInsert:
		return 45
	case ui.KeyDelete:
		return 46
	case ui.KeyF1, ui.KeyF2, ui.KeyF3, ui.KeyF4, ui.KeyF5, ui.KeyF6, ui.KeyF7, ui.KeyF8, ui.KeyF9, ui.KeyF10, ui.KeyF11, ui.KeyF12:
		return 112 + int(k-ui.KeyF1)
	case ui.KeySemicolon:
		return 186
	case ui.KeyEqual:
		return 187
	case ui.KeyComma:
		return 188
	case ui.KeyMinus:
		return 189
	case ui.KeyPeriod:
		return 190
	case ui.KeySlash:
		return 191
	case ui.KeyBackquote:
		return 192
	case ui.KeyBracketLeft:
		return 219
	case ui.KeyBackslash:
		return 220
	case ui.KeyBracketRight:
		return 221
	case ui.KeyQuote:
		return 222
	case ui.KeyContextMenu:
		return 0x5D
	}
	return 0
}

// win32CodeVirtual maps a physical key code to a Windows virtual-key code for
// keys whose meaning is the same on every layout. It is the complete set the
// UI exposes beyond letters, digits and the keys matched by Key.
func win32CodeVirtual(code ui.KeyCode) int {
	switch code {
	case ui.CodeEnter:
		return 0x0D
	case ui.CodeEscape:
		return 0x1B
	case ui.CodeBackspace:
		return 0x08
	case ui.CodeTab:
		return 0x09
	case ui.CodeSpace:
		return 0x20
	case ui.CodeCapsLock:
		return 0x14
	case ui.CodePrintScreen:
		return 0x2C
	case ui.CodeScrollLock:
		return 0x91
	case ui.CodePause:
		return 0x13
	case ui.CodeInsert:
		return 0x2D
	case ui.CodeHome:
		return 0x24
	case ui.CodePageUp:
		return 0x21
	case ui.CodeDelete:
		return 0x2E
	case ui.CodeEnd:
		return 0x23
	case ui.CodePageDown:
		return 0x22
	case ui.CodeArrowLeft:
		return 0x25
	case ui.CodeArrowUp:
		return 0x26
	case ui.CodeArrowRight:
		return 0x27
	case ui.CodeArrowDown:
		return 0x28
	case ui.CodeNumLock:
		return 0x90
	case ui.CodeNumpadDivide:
		return 0x6F
	case ui.CodeNumpadMultiply:
		return 0x6A
	case ui.CodeNumpadSubtract:
		return 0x6D
	case ui.CodeNumpadAdd:
		return 0x6B
	case ui.CodeNumpadEnter:
		return 0x0D
	case ui.CodeNumpad1:
		return 0x61
	case ui.CodeNumpad2:
		return 0x62
	case ui.CodeNumpad3:
		return 0x63
	case ui.CodeNumpad4:
		return 0x64
	case ui.CodeNumpad5:
		return 0x65
	case ui.CodeNumpad6:
		return 0x66
	case ui.CodeNumpad7:
		return 0x67
	case ui.CodeNumpad8:
		return 0x68
	case ui.CodeNumpad9:
		return 0x69
	case ui.CodeNumpad0:
		return 0x60
	case ui.CodeNumpadDecimal:
		return 0x6E
	case ui.CodeNumpadEqual:
		return 0x92
	case ui.CodeNumpadComma:
		return 0x6C
	case ui.CodeContextMenu:
		return 0x5D
	case ui.CodeIntlBackslash:
		return 0xE2
	case ui.CodeIntlRo:
		return 0xC1
	case ui.CodeIntlYen:
		return 0xD4
	case ui.CodeKanaMode:
		return 0x15
	case ui.CodeConvert:
		return 0x1C
	case ui.CodeNonConvert:
		return 0x1D
	case ui.CodeLang1:
		return 0x72
	case ui.CodeLang2:
		return 0x73
	case ui.CodeLang3:
		return 0x74
	case ui.CodeLang4:
		return 0x75
	case ui.CodePower:
		return 0x5E
	case ui.CodeAudioVolumeMute:
		return 0xAD
	case ui.CodeAudioVolumeDown:
		return 0xAE
	case ui.CodeAudioVolumeUp:
		return 0xAF
	}
	switch code {
	case ui.CodeF1:
		return 0x70
	case ui.CodeF2:
		return 0x71
	case ui.CodeF3:
		return 0x72
	case ui.CodeF4:
		return 0x73
	case ui.CodeF5:
		return 0x74
	case ui.CodeF6:
		return 0x75
	case ui.CodeF7:
		return 0x76
	case ui.CodeF8:
		return 0x77
	case ui.CodeF9:
		return 0x78
	case ui.CodeF10:
		return 0x79
	case ui.CodeF11:
		return 0x7A
	case ui.CodeF12:
		return 0x7B
	case ui.CodeF13:
		return 0x7C
	case ui.CodeF14:
		return 0x7D
	case ui.CodeF15:
		return 0x7E
	case ui.CodeF16:
		return 0x7F
	case ui.CodeF17:
		return 0x80
	case ui.CodeF18:
		return 0x81
	case ui.CodeF19:
		return 0x82
	case ui.CodeF20:
		return 0x83
	case ui.CodeF21:
		return 0x84
	case ui.CodeF22:
		return 0x85
	case ui.CodeF23:
		return 0x86
	case ui.CodeF24:
		return 0x87
	}
	return 0
}

func win32Unicode(ev ui.InputEvent) int {
	if ev.Kind == ui.InputText && ev.Text != "" {
		r := []rune(ev.Text)
		if len(r) > 0 {
			return int(r[0])
		}
	}
	switch {
	case ev.Key >= ui.KeyA && ev.Key <= ui.KeyZ:
		return int('a' + ev.Key - ui.KeyA)
	case ev.Key >= ui.Key0 && ev.Key <= ui.Key9:
		return int('0' + ev.Key - ui.Key0)
	}
	switch ev.Key {
	case ui.KeySpace:
		return 32
	case ui.KeyEnter:
		return 13
	case ui.KeyTab:
		return 9
	case ui.KeyBackspace:
		return 8
	case ui.KeyEscape:
		return 27
	}
	return 0
}

// win32ScanCode maps a physical key to the PC scan code Windows programs
// receive. The UI gives us physical keys, so arrows and modifiers can carry
// the codes that applications reading scan codes expect instead of a zero.
func win32ScanCode(ev ui.InputEvent) int {
	if sc := win32CodeScan(ev.Code); sc != 0 {
		return sc
	}
	switch ev.Key {
	case ui.KeyEscape:
		return 0x01
	case ui.KeyBackspace:
		return 0x0E
	case ui.KeyTab:
		return 0x0F
	case ui.KeyEnter:
		return 0x1C
	case ui.KeySpace:
		return 0x39
	case ui.KeyLeft:
		return 0x4B
	case ui.KeyRight:
		return 0x4D
	case ui.KeyUp:
		return 0x48
	case ui.KeyDown:
		return 0x50
	case ui.KeyHome:
		return 0x47
	case ui.KeyEnd:
		return 0x4F
	case ui.KeyPageUp:
		return 0x49
	case ui.KeyPageDown:
		return 0x51
	case ui.KeyInsert:
		return 0x52
	case ui.KeyDelete:
		return 0x53
	}
	if ev.Key >= ui.KeyA && ev.Key <= ui.KeyZ {
		row := []int{0x1E, 0x30, 0x2E, 0x20, 0x12, 0x21, 0x22, 0x23, 0x17, 0x24, 0x25, 0x26, 0x32, 0x31, 0x18, 0x19, 0x10, 0x13, 0x1F, 0x14, 0x16, 0x2F, 0x11, 0x2D, 0x15, 0x2C}
		return row[int(ev.Key-ui.KeyA)]
	}
	if ev.Key >= ui.Key0 && ev.Key <= ui.Key9 {
		row := []int{0x0B, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0A}
		return row[int(ev.Key-ui.Key0)]
	}
	if ev.Key >= ui.KeyF1 && ev.Key <= ui.KeyF12 {
		row := []int{0x3B, 0x3C, 0x3D, 0x3E, 0x3F, 0x40, 0x41, 0x42, 0x43, 0x44, 0x57, 0x58}
		return row[int(ev.Key-ui.KeyF1)]
	}
	switch ev.Key {
	case ui.KeySemicolon:
		return 0x27
	case ui.KeyEqual:
		return 0x0D
	case ui.KeyComma:
		return 0x33
	case ui.KeyMinus:
		return 0x0C
	case ui.KeyPeriod:
		return 0x34
	case ui.KeySlash:
		return 0x35
	case ui.KeyBackquote:
		return 0x29
	case ui.KeyBracketLeft:
		return 0x1A
	case ui.KeyBackslash:
		return 0x2B
	case ui.KeyBracketRight:
		return 0x1B
	case ui.KeyQuote:
		return 0x28
	}
	return 0
}

// win32CodeScan maps physical keys to their PC set-1 scan codes. Keys with
// no scan code on a PC keyboard (media and browser keys) return 0, which
// win32-input-mode accepts.
func win32CodeScan(code ui.KeyCode) int {
	switch code {
	case ui.CodeEscape:
		return 0x01
	case ui.CodeBackspace:
		return 0x0E
	case ui.CodeTab:
		return 0x0F
	case ui.CodeEnter:
		return 0x1C
	case ui.CodeSpace:
		return 0x39
	case ui.CodeCapsLock:
		return 0x3A
	case ui.CodePrintScreen:
		return 0x37
	case ui.CodeScrollLock:
		return 0x46
	case ui.CodePause:
		return 0x45
	case ui.CodeInsert:
		return 0x52
	case ui.CodeHome:
		return 0x47
	case ui.CodePageUp:
		return 0x49
	case ui.CodeDelete:
		return 0x53
	case ui.CodeEnd:
		return 0x4F
	case ui.CodePageDown:
		return 0x51
	case ui.CodeArrowLeft:
		return 0x4B
	case ui.CodeArrowUp:
		return 0x48
	case ui.CodeArrowRight:
		return 0x4D
	case ui.CodeArrowDown:
		return 0x50
	case ui.CodeNumLock:
		return 0x45
	case ui.CodeNumpadDivide:
		return 0x35
	case ui.CodeNumpadMultiply:
		return 0x37
	case ui.CodeNumpadSubtract:
		return 0x4A
	case ui.CodeNumpadAdd:
		return 0x4E
	case ui.CodeNumpadEnter:
		return 0x1C
	case ui.CodeNumpad1:
		return 0x4F
	case ui.CodeNumpad2:
		return 0x50
	case ui.CodeNumpad3:
		return 0x51
	case ui.CodeNumpad4:
		return 0x4B
	case ui.CodeNumpad5:
		return 0x4C
	case ui.CodeNumpad6:
		return 0x4D
	case ui.CodeNumpad7:
		return 0x47
	case ui.CodeNumpad8:
		return 0x48
	case ui.CodeNumpad9:
		return 0x49
	case ui.CodeNumpad0:
		return 0x52
	case ui.CodeNumpadDecimal:
		return 0x53
	case ui.CodeNumpadEqual:
		return 0x59
	case ui.CodeNumpadComma:
		return 0x7E
	case ui.CodeContextMenu:
		return 0x5D
	case ui.CodeIntlBackslash:
		return 0x56
	case ui.CodeIntlRo:
		return 0x73
	case ui.CodeIntlYen:
		return 0x7D
	case ui.CodeKanaMode:
		return 0x70
	case ui.CodeConvert:
		return 0x79
	case ui.CodeNonConvert:
		return 0x7B
	case ui.CodePower:
		return 0x5E
	}
	switch code {
	case ui.CodeF1:
		return 0x3B
	case ui.CodeF2:
		return 0x3C
	case ui.CodeF3:
		return 0x3D
	case ui.CodeF4:
		return 0x3E
	case ui.CodeF5:
		return 0x3F
	case ui.CodeF6:
		return 0x40
	case ui.CodeF7:
		return 0x41
	case ui.CodeF8:
		return 0x42
	case ui.CodeF9:
		return 0x43
	case ui.CodeF10:
		return 0x44
	case ui.CodeF11:
		return 0x57
	case ui.CodeF12:
		return 0x58
	case ui.CodeF13:
		return 0x64
	case ui.CodeF14:
		return 0x65
	case ui.CodeF15:
		return 0x66
	case ui.CodeF16:
		return 0x67
	case ui.CodeF17:
		return 0x68
	case ui.CodeF18:
		return 0x69
	case ui.CodeF19:
		return 0x6A
	case ui.CodeF20:
		return 0x6B
	case ui.CodeF21:
		return 0x6C
	case ui.CodeF22:
		return 0x6D
	case ui.CodeF23:
		return 0x6E
	case ui.CodeF24:
		return 0x6F
	}
	return 0
}

// win32ControlState sets the side-aware control bits of win32-input-mode.
// Bit 0x01 is right Alt, 0x02 left Alt, 0x04 right Ctrl, 0x08 left Ctrl.
func win32ControlState(ev ui.InputEvent) int {
	var cs int
	if ev.Mods&ui.Shift != 0 {
		cs |= 0x10
	}
	if ev.Mods&ui.Ctrl != 0 {
		if ev.Code == ui.CodeControlRight {
			cs |= 0x04
		} else {
			cs |= 0x08
		}
	}
	if ev.Mods&ui.Alt != 0 {
		if ev.Code == ui.CodeAltRight {
			cs |= 0x01
		} else {
			cs |= 0x02
		}
	}
	return cs
}

// win32KeyPacket encodes one win32-input-mode event:
// CSI Vk;Sc;Uc;Kd;Cs;Rc _
func win32KeyPacket(ev ui.InputEvent) ([]byte, bool) {
	if ev.Kind != ui.InputKeyDown && ev.Kind != ui.InputKeyUp && ev.Kind != ui.InputText {
		return nil, false
	}
	vk, uc := win32VirtualKey(ev), win32Unicode(ev)
	if vk == 0 && uc == 0 {
		return nil, false
	}
	down := 1
	if ev.Kind == ui.InputKeyUp {
		down = 0
	}
	repeat := 1
	return []byte(fmt.Sprintf("\x1b[%d;%d;%d;%d;%d;%d_", vk, win32ScanCode(ev), uc, down, win32ControlState(ev), repeat)), true
}

func kittyKeyCode(ev ui.InputEvent) int {
	switch ev.Key {
	case ui.KeyEscape:
		return 27
	case ui.KeyEnter:
		return 13
	case ui.KeyTab:
		return 9
	case ui.KeyBackspace:
		return 127
	case ui.KeySpace:
		return 32
	}
	if ev.Key >= ui.KeyA && ev.Key <= ui.KeyZ {
		return int('a' + ev.Key - ui.KeyA)
	}
	if ev.Key >= ui.Key0 && ev.Key <= ui.Key9 {
		return int('0' + ev.Key - ui.Key0)
	}
	switch ev.Key {
	case ui.KeyMinus:
		return '-'
	case ui.KeyEqual:
		return '='
	case ui.KeyComma:
		return ','
	case ui.KeyPeriod:
		return '.'
	case ui.KeySlash:
		return '/'
	case ui.KeySemicolon:
		return ';'
	case ui.KeyQuote:
		return '\''
	case ui.KeyBracketLeft:
		return '['
	case ui.KeyBracketRight:
		return ']'
	case ui.KeyBackslash:
		return '\\'
	case ui.KeyBackquote:
		return '`'
	}
	return 0
}

// kittyKeySequence encodes a key for the Kitty keyboard protocol. Flags:
// 1 disambiguate, 2 report event types, 4 alternate keys, 8 all keys as
// escape codes, 16 associated text. Functional keys keep their legacy CSI
// forms and only gain an explicit modifier/event field; encoding them as
// CSI 57352u makes programs such as Claude Code ignore arrow keys.
func kittyKeySequence(ev ui.InputEvent, flags int, release bool) (string, bool) {
	if flags == 0 {
		return "", false
	}
	if release && flags&2 == 0 {
		return "", false
	}
	mod := 1
	if ev.Mods&ui.Shift != 0 {
		mod++
	}
	if ev.Mods&ui.Alt != 0 {
		mod += 2
	}
	if ev.Mods&ui.Ctrl != 0 {
		mod += 4
	}
	if ev.Mods&ui.Super != 0 {
		mod += 8
	}
	event := 1
	if ev.Repeat {
		event = 2
	}
	if release {
		event = 3
	}
	eventField := ""
	if flags&2 != 0 {
		eventField = ":" + strconv.Itoa(event)
	}

	// Functional keys use CSI 1;mods A/B/C/D/H/F, CSI number;mods ~ and
	// CSI 1;mods P/Q/S. The private-use key codes are constants, not wire
	// encodings.
	switch ev.Key {
	case ui.KeyUp, ui.KeyDown, ui.KeyRight, ui.KeyLeft:
		final := byte('A')
		switch ev.Key {
		case ui.KeyDown:
			final = 'B'
		case ui.KeyRight:
			final = 'C'
		case ui.KeyLeft:
			final = 'D'
		}
		return fmt.Sprintf("\x1b[1;%d%s%c", mod, eventField, final), true
	case ui.KeyHome, ui.KeyEnd:
		final := byte('H')
		if ev.Key == ui.KeyEnd {
			final = 'F'
		}
		return fmt.Sprintf("\x1b[1;%d%s%c", mod, eventField, final), true
	case ui.KeyInsert, ui.KeyDelete, ui.KeyPageUp, ui.KeyPageDown:
		code := 2
		switch ev.Key {
		case ui.KeyDelete:
			code = 3
		case ui.KeyPageUp:
			code = 5
		case ui.KeyPageDown:
			code = 6
		}
		return fmt.Sprintf("\x1b[%d;%d%s~", code, mod, eventField), true
	case ui.KeyF1, ui.KeyF2, ui.KeyF3, ui.KeyF4, ui.KeyF5, ui.KeyF6, ui.KeyF7, ui.KeyF8, ui.KeyF9, ui.KeyF10, ui.KeyF11, ui.KeyF12:
		code, final := 0, byte('~')
		switch ev.Key {
		case ui.KeyF1:
			code, final = 1, 'P'
		case ui.KeyF2:
			code, final = 1, 'Q'
		case ui.KeyF3:
			code = 13
		case ui.KeyF4:
			code, final = 1, 'S'
		case ui.KeyF5:
			code = 15
		case ui.KeyF6:
			code = 17
		case ui.KeyF7:
			code = 18
		case ui.KeyF8:
			code = 19
		case ui.KeyF9:
			code = 20
		case ui.KeyF10:
			code = 21
		case ui.KeyF11:
			code = 23
		case ui.KeyF12:
			code = 24
		}
		return fmt.Sprintf("\x1b[%d;%d%s%c", code, mod, eventField, final), true
	}

	code := kittyKeyCode(ev)
	if code == 0 {
		return "", false
	}
	ambiguous := ev.Key == ui.KeyEscape || mod > 1 || flags&8 != 0 || flags&16 != 0
	if !ambiguous {
		return "", false
	}

	var key strings.Builder
	key.WriteString(strconv.Itoa(code))
	if flags&4 != 0 {
		shifted, base := kittyAlternateKeys(ev, code)
		if shifted != 0 || base != 0 {
			key.WriteByte(':')
			if shifted != 0 {
				key.WriteString(strconv.Itoa(shifted))
			}
			if base != 0 {
				key.WriteByte(':')
				key.WriteString(strconv.Itoa(base))
			}
		}
	}
	fmt.Fprintf(&key, ";%d", mod)
	if flags&2 != 0 {
		fmt.Fprintf(&key, ":%d", event)
	}
	if flags&16 != 0 && !release {
		text := ev.Text
		if text == "" {
			text = string(rune(code))
		}
		if text != "" {
			key.WriteByte(';')
			for i, r := range []rune(text) {
				if i > 0 {
					key.WriteByte(':')
				}
				key.WriteString(strconv.Itoa(int(r)))
			}
		}
	}
	key.WriteByte('u')
	return "\x1b[" + key.String(), true
}

// kittyAlternateKeys returns the shifted and base-layout key codes requested
// by flag 4. A layout we cannot inspect still gets the common US shifted form.
func kittyAlternateKeys(ev ui.InputEvent, code int) (shifted, base int) {
	if ev.Mods&ui.Shift != 0 {
		switch {
		case code >= 'a' && code <= 'z':
			shifted = code - 'a' + 'A'
		case code >= '0' && code <= '9':
			shifted = int(")!@#$%^&*("[code-'0'])
		default:
			if alt, ok := shiftedPunctuation[byte(code)]; ok {
				shifted = int(alt)
			}
		}
	}
	if ev.Physical != 0 && ev.Physical != ev.Key {
		base = kittyKeyCode(ui.InputEvent{Key: ev.Physical})
	}
	return shifted, base
}

var shiftedPunctuation = map[byte]byte{
	'-': '_', '=': '+', '[': '{', ']': '}', '\\': '|',
	';': ':', '\'': '"', ',': '<', '.': '>', '/': '?', '`': '~',
}

func termKeySequence(ev ui.InputEvent, appCursor bool) string {
	mod := 1
	if ev.Mods&ui.Shift != 0 {
		mod++
	}
	if ev.Mods&ui.Alt != 0 {
		mod += 2
	}
	if ev.Mods&ui.Ctrl != 0 {
		mod += 4
	}
	csi := func(code int, final byte) string {
		if mod > 1 {
			return fmt.Sprintf("\x1b[%d;%d%c", code, mod, final)
		}
		return fmt.Sprintf("\x1b[%d%c", code, final)
	}
	switch ev.Key {
	case ui.KeyEnter:
		if ev.Mods&ui.Alt != 0 {
			return "\x1b\r"
		}
		return "\r"
	case ui.KeyBackspace:
		switch {
		case ev.Mods&ui.Alt != 0:
			return "\x1b\x7f"
		case ev.Mods&ui.Ctrl != 0:
			return "\x08"
		}
		return "\x7f"
	case ui.KeyTab:
		if ev.Mods&ui.Shift != 0 {
			return "\x1b[Z"
		}
		if ev.Mods&ui.Alt != 0 {
			return "\x1b\t"
		}
		return "\t"
	case ui.KeyEscape:
		return "\x1b"
	case ui.KeyUp, ui.KeyDown, ui.KeyRight, ui.KeyLeft:
		final := byte('A')
		switch ev.Key {
		case ui.KeyDown:
			final = 'B'
		case ui.KeyRight:
			final = 'C'
		case ui.KeyLeft:
			final = 'D'
		}
		if mod > 1 {
			return fmt.Sprintf("\x1b[1;%d%c", mod, final)
		}
		if appCursor {
			return "\x1bO" + string(final)
		}
		return "\x1b[" + string(final)
	case ui.KeyHome, ui.KeyEnd:
		final := byte('H')
		if ev.Key == ui.KeyEnd {
			final = 'F'
		}
		if mod > 1 {
			return fmt.Sprintf("\x1b[1;%d%c", mod, final)
		}
		if appCursor {
			return "\x1bO" + string(final)
		}
		return "\x1b[" + string(final)
	case ui.KeyInsert:
		return csi(2, '~')
	case ui.KeyDelete:
		return csi(3, '~')
	case ui.KeyPageUp:
		return csi(5, '~')
	case ui.KeyPageDown:
		return csi(6, '~')
	case ui.KeyF1, ui.KeyF2, ui.KeyF3, ui.KeyF4:
		final := byte('P')
		switch ev.Key {
		case ui.KeyF2:
			final = 'Q'
		case ui.KeyF3:
			final = 'R'
		case ui.KeyF4:
			final = 'S'
		}
		if mod > 1 {
			return fmt.Sprintf("\x1b[1;%d%c", mod, final)
		}
		return "\x1bO" + string(final)
	case ui.KeyF5, ui.KeyF6, ui.KeyF7, ui.KeyF8, ui.KeyF9, ui.KeyF10, ui.KeyF11, ui.KeyF12:
		code := map[ui.Key]int{ui.KeyF5: 15, ui.KeyF6: 17, ui.KeyF7: 18, ui.KeyF8: 19, ui.KeyF9: 20, ui.KeyF10: 21, ui.KeyF11: 23, ui.KeyF12: 24}[ev.Key]
		return csi(code, '~')
	}
	return ""
}

// isTermSearchChord keeps the plain Ctrl+F chord out of the terminal's own
// shortcuts. Readline uses Ctrl+F as forward-char and vim uses it as page-down,
// so search opens with Cmd+F on macOS and Ctrl+Shift+F elsewhere, the same
// chords as the common terminal emulators. Ctrl+F itself is left to the shell.
func isTermSearchChord(ev ui.InputEvent) bool {
	if ev.Key != ui.KeyF {
		return false
	}
	if runtime.GOOS == "darwin" {
		return ev.Mods&ui.Super != 0 && ev.Mods&ui.Shift == 0
	}
	return ev.Mods&ui.Ctrl != 0 && ev.Mods&ui.Shift != 0
}

// terminalInputGoesLive reports whether an input event actually goes to the
// shell, and so should return a scrolled-back viewport to the live screen.
// Modifier keys and shortcuts that only read the buffer (copy, select all,
// search) must leave the viewport where it is: jumping to the bottom on Cmd
// alone, or before Cmd+C can copy, loses the lines the user scrolled up to
// read. This matches iTerm2, Terminal.app and MobaXterm.
func terminalInputGoesLive(ev ui.InputEvent) bool {
	if ev.Kind == ui.InputText {
		return ev.Text != ""
	}
	if ev.Kind != ui.InputKeyDown {
		return false
	}
	// A lone modifier, an input-method key or an unmapped key types nothing.
	if ev.Key == ui.KeyUnknown {
		return false
	}
	// Command (Super) shortcuts belong to the app, not the shell. Paste is
	// the one that writes input, so it resumes the live view; copy, select
	// all and search only read the buffer.
	if ev.Mods&ui.Super != 0 {
		return ev.Key == ui.KeyV
	}
	// Ctrl+Shift is the copy/paste family outside macOS. Copy and search
	// leave the viewport alone; paste and ordinary control characters write
	// input and resume live. Ctrl+Shift+Up/Down jumps between prompts.
	if ev.Mods&ui.Ctrl != 0 && ev.Mods&ui.Shift != 0 {
		switch ev.Key {
		case ui.KeyC, ui.KeyF, ui.KeyUp, ui.KeyDown:
			return false
		default:
			return true
		}
	}
	return true
}

// terminalInputCopies reports a shortcut that only reads the buffer on the
// current platform. Ctrl+C is SIGINT normally, but it copies when a selection
// exists (Windows/Linux), and that copy must not discard the scroll position
// before the selection is read.
func terminalInputCopies(ts *termState, ev ui.InputEvent) bool {
	if ev.Kind != ui.InputKeyDown {
		return false
	}
	switch ev.Key {
	case ui.KeyC:
		if ev.Mods&ui.Super != 0 {
			return true
		}
		return ev.Mods&ui.Ctrl != 0 && (ev.Mods&ui.Shift != 0 || (ts != nil && ts.sel.active))
	case ui.KeyA:
		return ev.Mods&ui.Super != 0
	}
	return false
}

// terminalInput translates native key events to the byte sequences an xterm
// expects. Text events carry printable characters; control combinations and
// navigation keys are mapped explicitly.
// termTextClient hands the text an input method commits, and the text the
// user types, to the terminal's input switch, and reports the caret so the
// method's window follows it. It replaces the 0.11 TextCaret/InputMethod pair.
type termTextClient struct {
	d     *desk
	ts    *termState
	input func(ui.InputEvent)
}

func (c termTextClient) InsertText(text string, replace bool, from, to int) {
	if c.ts == nil || c.input == nil || text == "" {
		return
	}
	mods := ui.Modifiers(0)
	if cur := ui.Current(); cur != nil {
		mods = cur.Modifiers()
	}
	c.input(ui.InputEvent{Kind: ui.InputText, Text: text, Mods: mods})
}

// Compose leaves the composition to the platform's own window: the terminal
// takes the text once the input method commits it.
func (c termTextClient) Compose(text string, caret int, replace bool, from, to int) {}

func (c termTextClient) EndComposition() {}

func (c termTextClient) TextInputState() ui.TextInputState {
	if c.ts == nil {
		return ui.TextInputState{}
	}
	return ui.TextInputState{Caret: c.ts.inputCaret(), Multiline: true}
}

// wireTerminal gives a terminal's element its typed and composed text, keys,
// pointer and wheel. It replaces the 0.11 Bind/TextCaret/InputMethod and
// HandleInput chain; input is the terminal's own input switch, as the host
// and the local terminals differ in it.
func (d *desk) wireTerminal(ts *termState, el ui.Element, input func(ui.InputEvent)) ui.Element {
	el.OnKey(func(k ui.KeyEvent) bool {
		if terminalAppShortcut(k) {
			// The window's shortcut takes it, as a terminal emulator leaves
			// its own menu keys to the app; the shell never sees them.
			return false
		}
		input(ui.InputEvent{Kind: ui.InputKeyDown, Key: k.Key, Physical: k.Physical, Code: k.Code, Mods: k.Mods, Repeat: k.Repeat})
		return true
	})
	el.OnKeyUp(func(k ui.KeyEvent) bool {
		if terminalAppShortcut(k) {
			return false
		}
		input(ui.InputEvent{Kind: ui.InputKeyUp, Key: k.Key, Physical: k.Physical, Code: k.Code, Mods: k.Mods, Repeat: k.Repeat})
		return true
	})
	el.OnPointer(func(ev ui.PointerEvent) { d.terminalPointer(ts, ev, input) })
	el.OnScroll(func(ev ui.ScrollEvent) bool { return d.terminalScroll(ts, ev) })
	el.TextClient(termTextClient{d: d, ts: ts, input: input})
	return el
}

// terminalAppShortcut reports a key the app registers window-wide. A
// terminal that kept every key would swallow Cmd+N, Cmd+S and Cmd+R before
// the window could act on them.
func terminalAppShortcut(k ui.KeyEvent) bool {
	switch k.Key {
	case ui.KeyN:
		return k.Mods == ui.Cmd || k.Mods == ui.Cmd|ui.Shift
	case ui.KeyT:
		return k.Mods == ui.Cmd|ui.Shift
	case ui.KeyS, ui.KeyR:
		return k.Mods == ui.Cmd
	}
	return false
}

// terminalCanvasBox makes a terminal's canvas: it paints the screen, takes
// the focus on a press, and is wired for keys, text, pointer and wheel.
func (d *desk) terminalCanvasBox(label string, ts *termState, input func(ui.InputEvent)) ui.Element {
	canvas := ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Cursor(s.CursorText), s.Background(terminalSurface)).
		Focusable().FocusRing(false).Label(label)
	d.wireTerminal(ts, canvas, input)
	ts.handle = canvas
	canvas.OnFocus(func(on bool) {
		if on {
			d.textFocus = false
		}
	})
	canvas.Draw(func(p *ui.Painter, r ui.Rect) {
		d.drawTerminalLocked(p, r, ts, ts.handle.Focused())
	})
	canvas.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 {
			ts.handle.Focus()
		}
	})
	canvas.OnClick(func() { ts.handle.Focus() })
	return canvas
}

func (d *desk) terminalPointer(ts *termState, ev ui.PointerEvent, input func(ui.InputEvent)) {
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button == 1 && d.settings.RightClickPaste && ts.shellWriter() != nil {
			ts.handle.Focus()
			d.pasteTerminal(ts)
			return
		}
		input(ui.InputEvent{Kind: ui.InputPointerDown, X: ev.X, Y: ev.Y, Button: ev.Button, Clicks: ev.Clicks, Mods: ev.Mods})
	case ui.PointerRelease:
		input(ui.InputEvent{Kind: ui.InputPointerUp, X: ev.X, Y: ev.Y, Button: ev.Button, Clicks: ev.Clicks, Mods: ev.Mods})
	case ui.PointerMove:
		input(ui.InputEvent{Kind: inputPointerMove, X: ev.X, Y: ev.Y, Button: ev.Button, Mods: ev.Mods})
	}
}

func (d *desk) terminalScroll(ts *termState, ev ui.ScrollEvent) bool {
	var lines int
	if ev.Precise {
		// A touchpad reports pixels, many times a frame. Turning each event
		// into a whole line made a slow drag jump a row per event and a fast
		// one race; keep the fraction so the view follows the fingers.
		cell := float64(ts.geom.cellH)
		if cell <= 0 {
			cell = 18
		}
		ts.scrollAccum += float64(ev.DY) / cell
		lines = int(ts.scrollAccum)
		ts.scrollAccum -= float64(lines)
	} else {
		// A wheel notch reports whole or fractional notches, not pixels.
		ts.scrollAccum = 0
		lines = int(ev.DY / 60)
		if lines == 0 && ev.DY != 0 {
			lines = 1
			if ev.DY < 0 {
				lines = -1
			}
		}
	}
	before := ts.scroll
	d.scrollTerminal(ts, ui.InputEvent{X: ev.X, Y: ev.Y, Mods: ev.Mods}, lines)
	if ts.scroll != before {
		d.requestTerminalFrame(ts)
	}
	if ts.sel.dragging {
		if pos, row, col, edge, dist, ok := ts.selectionPointer(ev.X, ev.Y); ok {
			ts.sel.pointerRow, ts.sel.pointerCol = row, col
			ts.sel.edge, ts.sel.edgeDist = edge, dist
			ts.sel.focus = pos
			ts.sel.active = ts.sel.focus != ts.sel.anchor
			d.requestTerminalFrame(ts)
			if edge == 0 {
				ts.stopSelectionAutoScroll()
			} else {
				d.scheduleTermSelectionScroll(ts)
			}
		}
	}
	return true
}

// requestTerminalFrame asks for a frame after the viewport or selection
// changed. Both live beside the view's signals, so MyGo has no reason to draw
// by itself: without this the wheel changed the offset but the screen kept the
// old rows, and a drag showed no highlight until the release rebuilt the view.
// Repainting the terminal element is enough and, unlike invalidate, it does
// not take the element away while a pointer drag is in progress.
func (d *desk) requestTerminalFrame(ts *termState) {
	if d == nil || d.shuttingDown.Load() {
		return
	}
	if ts != nil && ts.handle.Valid() {
		ts.handle.Repaint()
		return
	}
	d.invalidate()
}

func (d *desk) terminalInput(ts *termState, ev ui.InputEvent) {
	if ts.scroll > 0 && terminalInputGoesLive(ev) && !terminalInputCopies(ts, ev) {
		// Typing while scrolled back means the user is done reading; keeping
		// the offset would hide the echo of what they type. Shortcuts that
		// only copy or select keep the viewport, so the selection stays put.
		ts.scroll = 0
	}
	switch ev.Kind {
	case ui.InputCommand:
		d.terminalCommand(ts, ev.Text)
		return
	case ui.InputPointerDown:
		if ts.scrollbarPress(ev.X, ev.Y) {
			d.requestTerminalFrame(ts)
			return
		}
		// The link modifier wins over mouse reporting, the way Cmd+click
		// opens a URL in iTerm2 even inside tmux with the mouse enabled.
		if ev.Mods&(ui.Cmd|ui.Ctrl) != 0 {
			if pos, ok := ts.pointerPos(ev.X, ev.Y); ok {
				if link := termLinkAt(ts, pos); link != "" {
					if ui.SafeToOpen(link) {
						ui.Current().OpenURL(link)
					} else {
						d.toastErr(L("不打开不安全的链接：") + link)
					}
					return
				}
			}
		}
		// A program that asked for mouse reporting owns clicks and drags;
		// Shift is the standard escape hatch back to local text selection.
		if ts.modes.reporting() && ev.Mods&ui.Shift == 0 && ev.Button >= 0 {
			if b, ok := xtermMouseButton(ev.Button); ok {
				if col, row, fine := ts.mouseCell(ev.X, ev.Y); fine {
					d.writeTermMouse(ts, b, col, row, false, false)
					ts.mouseDown, ts.mouseButton = true, b
					return
				}
			}
		}
		if ev.Button == 2 {
			d.pasteTerminal(ts)
			return
		}
		if ev.Button != 0 {
			return
		}
		ts.syncScrollback()
		if ev.Clicks >= 2 {
			if pos, ok := ts.pointerPos(ev.X, ev.Y); ok {
				if ev.Clicks >= 3 {
					ts.selectLineAt(pos)
				} else {
					ts.selectWordAt(pos)
				}
				d.requestTerminalFrame(ts)
			}
			return
		}
		if pos, ok := ts.pointerPos(ev.X, ev.Y); ok {
			top := ts.geom.history - ts.geom.scroll
			ts.selDragGen++
			ts.stopSelectionAutoScroll()
			ts.sel = termSelection{
				anchor: pos, focus: pos, dragging: true,
				block:      ev.Mods&ui.Alt != 0,
				pointerRow: pos.line - top, pointerCol: pos.x,
			}
			d.requestTerminalFrame(ts)
		}
		return
	case inputPointerMove:
		if ts.barDrag {
			ts.scrollFromBar(ev.Y)
			d.requestTerminalFrame(ts)
			return
		}
		if ts.mouseDown && ts.modes.reporting() && ev.Button >= 0 && !ev.Canceled {
			if col, row, fine := ts.mouseCell(ev.X, ev.Y); fine {
				d.writeTermMouse(ts, ts.mouseButton, col, row, true, false)
				return
			}
		}
		if !ts.sel.dragging || ev.Button != 0 {
			return
		}
		pos, row, col, edge, dist, ok := ts.selectionPointer(ev.X, ev.Y)
		if !ok {
			return
		}
		prevEdge := ts.sel.edge
		ts.sel.pointerRow, ts.sel.pointerCol = row, col
		ts.sel.edge, ts.sel.edgeDist = edge, dist
		ts.sel.focus = pos
		ts.sel.active = ts.sel.focus != ts.sel.anchor
		d.requestTerminalFrame(ts)
		if edge == 0 {
			ts.stopSelectionAutoScroll()
			return
		}
		// Step once when the pointer enters an edge, then let the timer move
		// at a steady rate. Stepping on every move made speed depend on how
		// often the mouse reports motion, which overshot on fast drags.
		if prevEdge != edge {
			ts.scrollSelectionStep(edge, dist)
		}
		d.scheduleTermSelectionScroll(ts)
		return
	case ui.InputPointerUp:
		if ts.barDrag {
			ts.barDrag = false
			return
		}
		if ts.mouseDown {
			btn := ts.mouseButton
			ts.mouseDown = false
			if col, row, fine := ts.mouseCell(ev.X, ev.Y); fine && ts.modes.reporting() {
				d.writeTermMouse(ts, btn, col, row, false, true)
			}
			return
		}
		if !ts.sel.dragging {
			return
		}
		// Pointer-up can arrive at a different position than the last move;
		// record the final endpoint before copying or the tail is lost.
		if pos, row, col, edge, dist, ok := ts.selectionPointer(ev.X, ev.Y); ok {
			ts.sel.pointerRow, ts.sel.pointerCol = row, col
			ts.sel.edge, ts.sel.edgeDist = edge, dist
			ts.sel.focus = pos
			ts.sel.active = ts.sel.focus != ts.sel.anchor
		}
		ts.sel.dragging = false
		ts.selDragGen++
		ts.stopSelectionAutoScroll()
		if ts.sel.active && !ev.Canceled && d.settings.AutoCopySelection {
			d.copyTerminal(ts)
		}
		d.requestTerminalFrame(ts)
		return
	case ui.InputKeyDown:
		if isTermSearchChord(ev) {
			d.openTermSearch(ts)
			return
		}
	case inputScroll:
		return
	}
	if ts.shellWriter() == nil {
		return
	}
	if runtime.GOOS == "windows" && ts.emu.Win32Input() {
		if pkt, ok := win32KeyPacket(ev); ok {
			d.writeTerm(ts, pkt)
			return
		}
	}
	if ev.Kind == ui.InputKeyUp {
		if seq, ok := kittyKeySequence(ev, ts.emu.KittyFlags(), true); ok {
			d.writeTerm(ts, []byte(seq))
		}
		ts.kittySent = false
		return
	}
	if ev.Kind == ui.InputText {
		if ts.emu.KittyFlags()&8 != 0 && kittyKeyCode(ev) != 0 {
			return
		}
		if ts.kittySent {
			ts.kittySent = false
			return
		}
		if ev.Mods&(ui.Ctrl|ui.Super) == 0 {
			if ev.Mods&ui.Alt != 0 {
				d.writeTerm(ts, append([]byte{0x1b}, []byte(ev.Text)...))
			} else {
				d.writeTerm(ts, []byte(ev.Text))
			}
		}
		return
	}
	if ev.Kind != ui.InputKeyDown {
		return
	}
	if ev.Mods&ui.Super != 0 {
		switch ev.Key {
		case ui.KeyC:
			if ts.sel.active {
				d.copyTerminal(ts)
				return
			}
		case ui.KeyV:
			d.pasteTerminal(ts)
			return
		case ui.KeyA:
			d.terminalCommand(ts, "selectAll")
			return
		}
	}
	ts.kittySent = false
	if seq, ok := kittyKeySequence(ev, ts.emu.KittyFlags(), false); ok {
		ts.kittySent = true
		d.writeTerm(ts, []byte(seq))
		return
	}
	if ev.Mods&ui.Ctrl != 0 {
		if ev.Key == ui.KeyC && (ev.Mods&ui.Shift != 0 || ts.sel.active) {
			d.copyTerminal(ts)
			return
		}
		if ev.Key == ui.KeyV && ev.Mods&ui.Shift != 0 {
			d.pasteTerminal(ts)
			return
		}
		if ev.Key >= ui.KeyA && ev.Key <= ui.KeyZ {
			d.writeTerm(ts, []byte{byte(ev.Key-ui.KeyA) + 1})
			return
		}
		switch ev.Key {
		case ui.KeySpace:
			d.writeTerm(ts, []byte{0})
			return
		case ui.KeyBracketLeft:
			d.writeTerm(ts, []byte{0x1b})
			return
		case ui.KeyBackslash:
			d.writeTerm(ts, []byte{0x1c})
			return
		case ui.KeyBracketRight:
			d.writeTerm(ts, []byte{0x1d})
			return
		case ui.Key6, ui.KeyMinus:
			d.writeTerm(ts, []byte{0x1e})
			return
		case ui.KeySlash:
			d.writeTerm(ts, []byte{0x1f})
			return
		}
		// Ctrl with a navigation or function key falls through to the
		// xterm modifier encoding below (Ctrl+Left, Ctrl+Home, ...).
	}
	if ev.Mods&(ui.Ctrl|ui.Shift) == ui.Ctrl|ui.Shift {
		switch ev.Key {
		case ui.KeyUp:
			if ts.jumpPrompt(-1) {
				return
			}
		case ui.KeyDown:
			if ts.jumpPrompt(1) {
				return
			}
		}
	}
	seq := termKeySequence(ev, ts.modes.appCursor)
	if seq != "" {
		d.writeTerm(ts, []byte(seq))
	}
}

// scrollTerminal routes one wheel gesture. A full-screen program owns the
// screen: when it asked for mouse reporting the notch goes to it (tmux
// copy-mode, vim, htop), and otherwise the alternate screen gets cursor keys,
// the behavior xterm calls alternateScroll. The main screen's scrollback
// belongs to the shell, so it only scrolls while the main screen is active.
func (d *desk) scrollTerminal(ts *termState, ev ui.InputEvent, lines int) {
	if lines == 0 || ts.emu == nil {
		return
	}
	if ev.Mods&ui.Shift != 0 {
		// Shift+wheel always means "scroll my own history", even while a
		// full-screen program owns the mouse.
		if !ts.emu.IsAltScreen() {
			ts.scrollView(lines)
		}
		return
	}
	if !ts.emu.IsAltScreen() && !ts.modes.reporting() {
		ts.scrollView(lines)
		return
	}
	// A negative delta is a wheel-up gesture, the same sign scrollView uses
	// to move back into history.
	up := lines < 0
	notches := lines
	if notches < 0 {
		notches = -notches
	}
	if ts.modes.reporting() {
		col, row := ts.cellAtPoint(ev.X, ev.Y)
		seq := wheelMouseBytes(up, col, row, &ts.modes)
		for i := 0; i < notches && ts.shellWriter() != nil; i++ {
			_ = ts.pushInput(seq)
		}
		return
	}
	if !ts.modes.altScroll {
		// Alternate screen without mouse reporting or 1007: nothing to
		// scroll locally, and guessing at cursor keys would move a vim
		// cursor or a menu selection. tmux users scroll with its copy mode
		// or turn mouse on so the notches are forwarded above.
		return
	}
	seq := []byte("\x1b[A")
	if !up {
		seq = []byte("\x1b[B")
	}
	for i := 0; i < notches*3 && ts.shellWriter() != nil; i++ {
		_ = ts.pushInput(seq)
	}
}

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
