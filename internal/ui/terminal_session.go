package ui

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/pastetext"
	"github.com/wuhen8/fletra/internal/term"
)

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
	ts.input.Reset()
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
	if err := ts.input.PushTo(w, b); err != nil {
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
	if err := ts.input.PushToSync(w, b); err != nil {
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
	ts.osc.Scan(data, ts.handleOSC)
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
	if !d.settings.SkipMultilinePasteConfirm && pastetext.HasMultiline(string(raw)) {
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
