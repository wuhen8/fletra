package ui

import (
	"runtime"

	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/termproto"

	s "github.com/egoist/mygo/style"
)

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
		// Cmd/Ctrl+T opens a new local terminal; Cmd/Ctrl+Shift+T creates a
		// new task. Both belong to the window, not to the shell.
		return k.Mods == ui.Cmd || k.Mods == ui.Cmd|ui.Shift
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
		if ts.modes.Reporting() && ev.Mods&ui.Shift == 0 && ev.Button >= 0 {
			if b, ok := termproto.XtermMouseButton(ev.Button); ok {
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
		if ts.mouseDown && ts.modes.Reporting() && ev.Button >= 0 && !ev.Canceled {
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
			if col, row, fine := ts.mouseCell(ev.X, ev.Y); fine && ts.modes.Reporting() {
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
		if pkt, ok := termproto.Win32KeyPacket(termProtoEvent(ev)); ok {
			d.writeTerm(ts, pkt)
			return
		}
	}
	if ev.Kind == ui.InputKeyUp {
		if seq, ok := termproto.KittyKeySequence(termProtoEvent(ev), ts.emu.KittyFlags(), true); ok {
			d.writeTerm(ts, []byte(seq))
		}
		ts.kittySent = false
		return
	}
	if ev.Kind == ui.InputText {
		if ts.emu.KittyFlags()&8 != 0 && termproto.KittyKeyCode(termProtoEvent(ev)) != 0 {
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
	if seq, ok := termproto.KittyKeySequence(termProtoEvent(ev), ts.emu.KittyFlags(), false); ok {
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
	seq := termproto.KeySequence(termProtoEvent(ev), ts.modes.AppCursor)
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
	if !ts.emu.IsAltScreen() && !ts.modes.Reporting() {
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
	if ts.modes.Reporting() {
		col, row := ts.cellAtPoint(ev.X, ev.Y)
		seq := termproto.WheelMouseBytes(up, col, row, &ts.modes)
		for i := 0; i < notches && ts.shellWriter() != nil; i++ {
			_ = ts.pushInput(seq)
		}
		return
	}
	if !ts.modes.AltScroll {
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
