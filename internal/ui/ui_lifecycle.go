package ui

import (
	"runtime"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
)

func (d *desk) allTermStates() []*termState {
	seen := map[*termState]bool{}
	out := make([]*termState, 0, len(d.terms)+len(d.locals))
	add := func(ts *termState) {
		if ts != nil && !seen[ts] {
			seen[ts] = true
			out = append(out, ts)
		}
	}
	for _, ts := range d.terms {
		add(ts)
	}
	for _, ls := range d.locals {
		if ls != nil {
			add(ls.Term)
		}
	}
	return out
}

func (d *desk) visibleTermStates() map[*termState]bool {
	visible := map[*termState]bool{}
	add := func(ts *termState) {
		if ts != nil {
			visible[ts] = true
		}
	}
	switch d.screen {
	case screenHost:
		add(d.terms[d.currentSession])
	case screenLocal:
		if ls := d.locals[d.currentLocal]; ls != nil {
			add(ls.Term)
		}
	case screenTerms:
		for _, t := range d.terminalTabs() {
			switch t.Kind {
			case "host":
				add(d.terms[tabSession(t)])
			case "local":
				if ls := d.locals[t.HostID]; ls != nil {
					add(ls.Term)
				}
			}
		}
	}
	for _, dw := range d.detachedTabs {
		if dw == nil || dw.Closing {
			continue
		}
		i := d.tabIndex(dw.TabID)
		if i < 0 {
			continue
		}
		t := d.tabs[i]
		switch t.Kind {
		case "host":
			add(d.terms[tabSession(t)])
		case "local":
			if ls := d.locals[t.HostID]; ls != nil {
				add(ls.Term)
			}
		}
	}
	return visible
}

// trimTerminalFrameCaches releases the oldest hidden row caches once their
// estimated total exceeds the budget. It is cheap when there is nothing to do,
// so tab switches and screen changes can call it directly.
func (d *desk) trimTerminalFrameCaches() {
	visible := d.visibleTermStates()
	type candidate struct {
		ts   *termState
		size int64
		used time.Time
	}
	total := int64(0)
	hidden := make([]candidate, 0, len(d.terms)+len(d.locals))
	for _, ts := range d.allTermStates() {
		size := ts.frameCacheBytes()
		if size == 0 {
			continue
		}
		total += size
		if !visible[ts] {
			hidden = append(hidden, candidate{ts: ts, size: size, used: ts.frameLastUsed})
		}
	}
	if total <= terminalFrameCacheBudget || len(hidden) == 0 {
		return
	}
	sort.Slice(hidden, func(i, j int) bool {
		return hidden[i].used.Before(hidden[j].used)
	})
	for _, c := range hidden {
		c.ts.releaseFrameCache()
		total -= c.size
		if total <= terminalFrameCacheBudget {
			return
		}
	}
}

func (d *desk) toast(msg string) {
	d.notice, d.noticeErr = msg, false
	d.noticeAction, d.noticeActionFn = "", nil
}

func (d *desk) toastErr(msg string) {
	d.notice, d.noticeErr = msg, true
	d.noticeAction, d.noticeActionFn = "", nil
}

func (d *desk) showPendingToast() {
	c := ui.Current()
	if d.notice == "" {
		return
	}
	msg, isErr := d.notice, d.noticeErr
	action, actionFn := d.noticeAction, d.noticeActionFn
	d.notice, d.noticeAction, d.noticeActionFn = "", "", nil
	if isErr {
		c.AddToast(ui.Toast{Title: msg, Type: "error", Timeout: 6 * time.Second, Action: action, OnAction: actionFn})
	} else {
		c.AddToast(ui.Toast{Title: msg, Timeout: 3 * time.Second, Action: action, OnAction: actionFn})
	}
}

// appShortcuts registers the window-wide keys. Dialogs build their own
// shortcuts, so a save in the file editor wins over the page shortcut.
func (d *desk) appShortcuts() {
	ui.Shortcut(ui.Cmd, ui.KeyT, func() { d.openLocalTerminal() })
	ui.Shortcut(ui.Cmd, ui.KeyN, func() { d.openNewHost() })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyN, func() { d.newFlow() })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyT, func() { d.newTask() })
	ui.Shortcut(ui.Cmd, ui.KeyS, func() {
		if ed := d.activeEditor(); ed != nil {
			d.saveFileEditor(ed)
			return
		}
		switch d.screen {
		case screenSettings:
			d.saveSettings(false)
		case screenFlow:
			d.saveFlowDraft(false)
		case screenTask:
			if d.taskRunning {
				d.toastErr(L("任务正在运行，保存不会生效"))
				return
			}
			d.saveTaskDraft(false)
		}
	})
	reconnectShortcut := func() {
		if d.screen != screenHost && d.screen != screenTerms {
			return
		}
		if d.current == "" {
			return
		}
		h, ok := d.host(d.current)
		if !ok {
			return
		}
		if hostproto.IsFTP(h.Protocol) {
			d.refreshFiles(d.current, d.prepareSFTPView(d.current).filesDir)
			return
		}
		ts := d.terms[d.sessionForHost(d.current)]
		live := d.screen == screenHost && ts != nil && ts.shellWriter() != nil
		if live && d.sidePanel == sidePanelStats {
			d.loadHostStats(h, true)
			return
		}
		d.reconnectHost(d.current)
	}
	ui.Shortcut(ui.Cmd, ui.KeyR, reconnectShortcut)
	if ui.Ctrl != ui.Cmd {
		// On macOS Cmd+R is the app shortcut. Also accept the literal Ctrl+R
		// asked for by keyboard users, but leave it to a focused live shell so
		// readline's reverse search still works.
		ui.Shortcut(ui.Ctrl, ui.KeyR, func() {
			if ts := d.terms[d.sessionForHost(d.current)]; ts != nil && ts.shellWriter() != nil {
				return
			}
			reconnectShortcut()
		})
	}
}

// windowMinimum keeps the OS resize floor in step with the visible chrome.
// With both sidebars collapsed only the 80px of icon rails and the terminal
// remain, so the window can shrink to a normal terminal size; expanding a
// sidebar raises the floor again instead of squeezing the terminal to nothing.
func (d *desk) windowMinimum() (int, int) {
	// No left rail or sidebar in the terminal-first layout. The right SFTP /
	// stats drawer is still a real Split pane, so only its width is added.
	right := 0
	if d.sidePanel != "" {
		right = int(minRightPanelWidth)
	}
	width := right + int(terminalMinWidth)
	height := 260
	if d.sidePanel != "" && height < 440 {
		height = 440
	}
	switch d.screen {
	case screenHost, screenLocal, screenTerms:
		if d.screen == screenTerms && len(d.terminalTabs()) > 1 && width < 620 {
			width = 620
		}
	default:
		if width < 760 {
			width = 760
		}
		if height < 540 {
			height = 540
		}
	}
	if width < 360 {
		width = 360
	}
	if height < 260 {
		height = 260
	}
	return width, height
}

func (d *desk) syncWindowMinimum() {
	w, h := d.windowMinimum()
	if d.win == nil {
		d.minWindowW, d.minWindowH = w, h
		return
	}
	if w == d.minWindowW && h == d.minWindowH {
		return
	}
	// MyGo grows an open window to a raised minimum itself, but calling it
	// from inside the frame callback is re-entrant on Windows: WM_SIZE can
	// rebuild the view while its element tree is still being created.
	// Apply the new floor after the current frame and coalesce bursts.
	if d.windowLimitsQueued {
		return
	}
	d.windowLimitsQueued = true
	d.win.Update(func() {
		d.windowLimitsQueued = false
		if d.win == nil || d.win.IsDestroyed() {
			return
		}
		nw, nh := d.windowMinimum()
		if nw == d.minWindowW && nh == d.minWindowH {
			return
		}
		d.minWindowW, d.minWindowH = nw, nh
		d.win.SetMinimumSize(nw, nh)
	})
}

// rootView builds the window shell once: the sidebar, the main area and the
// dialog host. Each region follows its own version, so a change rebuilds the
// region it belongs to instead of the whole tree.
func (d *desk) rootView() {
	d.ensureViewSignals()
	d.view()
}

// pressHoldsView reports whether a pointer press can start a click or drag
// that a view rebuild would cut short. Secondary presses and macOS's
// Ctrl+click open a native menu without a press target in the view; their
// release comes to the menu instead of the window, so deferring rebuilds for
// them leaves every later update waiting for another click.
func pressHoldsView(ev ui.InputEvent) bool {
	if ev.Button != 0 {
		return false
	}
	return runtime.GOOS != "darwin" || ev.Mods&ui.Ctrl == 0
}

// afterInput rebuilds the view once the input is handled, so a handler that
// changed the app's state is reflected by the next frame. Nothing is built
// again while a button is down: the element a press started on takes its
// moves and its release, and building the view again would take it away.
func (d *desk) afterInput(ev ui.InputEvent) {
	// Typing edits carry their own text: the field or the terminal already
	// has it, and rebuilding the view under the keys would take the focused
	// element away. The terminal consumes every key that reaches it, Enter
	// and Tab included. A field schedules a build for Enter, Escape, Tab and
	// shortcuts; one whose value the view reads live asks for a build itself,
	// in its OnChange.
	if d.terminalOwnsInput(ev) {
		return
	}
	if typingInput(ev) {
		if c := ui.Current(); c != nil && c.FocusTakesText() {
			return
		}
	}
	switch ev.Kind {
	case ui.InputCompose:
		d.scheduleView()
		return
	case ui.InputPointerDown:
		if pressHoldsView(ev) {
			d.pointerHeld = true
		}
		if ev.Button == 0 {
			d.tableActivated = false
			d.tablePointerAction = false
			d.tablePointerRegion = d.tableDataHit(ev.X, ev.Y)
		}
		return
	case ui.InputPointerUp:
		d.pointerHeld = false
		region := ""
		if ev.Button == 0 {
			region = d.tablePointerRegion
			d.tablePointerRegion = ""
			if ev.Canceled {
				region = ""
			}
		}
		if ev.Button == 1 && !ev.Canceled {
			// A right press opens a native context menu anchored to the
			// element under it. Rebuilding the view on the release would
			// remove that element and dismiss the menu at once. A cancel has
			// no menu left to keep, so it falls through and flushes work.
			return
		}
		// Let the element that owns a drag see the release first: rebuilding
		// here would take it away and leave the drag active forever.
		if d.tabDrag.active || d.hostDrag.active {
			// The pressed element owns the drag and sees this release after
			// the capture observer. Rebuild once it has, not only mark the
			// view dirty: the frame that follows would otherwise consume the
			// flag inside OnFrame, needing one more frame that no input asked
			// for, leaving a dropped tab or host at its old place until the
			// next click.
			if c := ui.Current(); c != nil {
				c.Post(func() {
					if d.shuttingDown.Load() {
						return
					}
					d.bumpView()
				})
			} else {
				d.bumpView()
			}
			return
		}
		// Rebuild after the event is dispatched, not during it: the element
		// that took the press still has to see the release and make its
		// click, and building the view again would take it away first. The
		// scrollbar also records where a drag left it in the frame after the
		// release; rebuilding before that frame would scroll back to the
		// offset the last frame showed.
		// The click handlers have run by now and the clicked control holds
		// the focus; a non-text control gives the keyboard back to the
		// terminal before the rebuild relocates what is focused. A text
		// field keeps it, and the native rebuild carries its focus and caret.
		d.keepTerminalKeyboardFocus()
		if c := ui.Current(); c != nil {
			c.Post(func() {
				if d.shuttingDown.Load() {
					return
				}
				// A plain press on a native table row is handled entirely by
				// MyGo's selection signal: no desktop state rebuilt by the
				// page depends on it. Keep the row mounted so the native
				// double click keeps its click count. Cell buttons and
				// activations still rebuild after their handlers run.
				if region != "" && !d.tablePointerAction && !d.tableActivated {
					return
				}
				d.bumpView()
			})
		} else {
			d.bumpView()
		}
		return
	case inputPointerMove:
		if d.pointerHeld {
			if d.hostDrag.active || d.tabDrag.active {
				d.rootEl.Repaint()
			}
			return
		}
	case ui.InputKeyUp:
		return
	}
	// A dialog footer writes only its caller's flag. Close the matching
	// layer in this same event: rebuilding may be deferred, and a dialog
	// that waits for the next input looks like a dead button.
	d.syncModalSignals()
	d.scheduleView()
}

// scheduleView builds the view again after the event being handled.
func (d *desk) scheduleView() {
	d.dirty = true
}

// doublePressed reports whether the press on id is the second of a double
// click. The platform counts the clicks of a press, but the view is built
// again after each input, which makes every press land on a new element and
// restarts that count: the time since the same row was last pressed is what
// tells a double click here.
func (d *desk) doublePressed(id string, now time.Time) bool {
	double := id != "" && d.lastPressID == id && now.Sub(d.lastPressAt) < 450*time.Millisecond
	d.lastPressID, d.lastPressAt = id, now
	return double
}

// bumpView rebuilds the view, on the main thread.
func (d *desk) bumpView() {
	// A dialog closed by a footer button or a background save leaves its
	// visibility signal up until the next build. Close it here, outside the
	// component body, where writing a signal is allowed.
	d.syncModalSignals()
	// A navigation or drawer change can raise or lower the minimum window
	// size. Sync after every rebuild, not only when the window first opens.
	d.syncWindowMinimum()
	d.ensureViewSignals()
	d.syncTableSelections()
	d.syncSettingsNav()
	d.syncTextSignals()
	if d.pointerHeld {
		d.bumpPending = true
		return
	}
	d.bumpPending = false
	d.ver.Set(d.ver.Get() + 1)
	d.navVer.Set(d.navVer.Get() + 1)
	d.pageVer.Set(d.pageVer.Get() + 1)
}

// ensureViewSignals makes the versions of the two regions the window keeps:
// the sidebar and the main area. Each region's dynamic follows its own
// version, so a page change does not rebuild the sidebar and the window's
// root elements stay in place.
func (d *desk) ensureViewSignals() {
	if d.ver == nil {
		d.ver = ui.NewSignal(0)
	}
	if d.navVer == nil {
		d.navVer = ui.NewSignal(0)
	}
	if d.navListVer == nil {
		d.navListVer = ui.NewSignal(0)
	}
	if d.headerVer == nil {
		d.headerVer = ui.NewSignal(0)
	}
	if d.pageVer == nil {
		d.pageVer = ui.NewSignal(0)
	}
	if d.modalDeclVer == nil {
		d.modalDeclVer = ui.NewSignal(0)
	}
	if d.hostStatusVer == nil {
		d.hostStatusVer = ui.NewSignal(0)
	}
	if d.sidePanelVer == nil {
		d.sidePanelVer = ui.NewSignal(0)
	}
	if d.taskRunVer == nil {
		d.taskRunVer = ui.NewSignal(0)
	}
	if d.batchRunVer == nil {
		d.batchRunVer = ui.NewSignal(0)
	}
	if d.searchVer == nil {
		d.searchVer = ui.NewSignal(0)
	}
	if d.modalBodyVer == nil {
		d.modalBodyVer = ui.NewSignal(0)
	}
	if d.settingsContentVer == nil {
		d.settingsContentVer = ui.NewSignal(0)
	}
	if d.authShowSig == nil {
		d.authShowSig = ui.NewSignal(false)
	}
	if d.authReadySig == nil {
		d.authReadySig = ui.NewSignal(false)
	}
	if d.authBusySig == nil {
		d.authBusySig = ui.NewSignal(false)
	}
	if d.hostDragVer == nil {
		d.hostDragVer = ui.NewSignal(0)
	}
	if d.tabDragVer == nil {
		d.tabDragVer = ui.NewSignal(0)
	}
	if d.dockHeightSig == nil {
		h := d.dockHeight
		if h <= 0 {
			h = defaultDockHeight
		}
		d.dockHeightSig = ui.NewSignal(h)
	}
}

func (d *desk) bumpSearch() {
	d.ensureViewSignals()
	d.syncTableSelections()
	d.syncTextSignals()
	d.searchVer.Set(d.searchVer.Get() + 1)
}

func (d *desk) bumpModalBody() {
	d.ensureViewSignals()
	d.syncTableSelections()
	d.syncTextSignals()
	d.modalBodyVer.Set(d.modalBodyVer.Get() + 1)
}

func (d *desk) bumpModalDecl() {
	d.ensureViewSignals()
	d.modalDeclVer.Set(d.modalDeclVer.Get() + 1)
}

// invalidateModals only re-declares dialog content through the persistent
// host layers. Opening or closing a dialog must not rebuild the page behind
// it; callers on the UI thread use this after changing a dialog flag/state.
func (d *desk) invalidateModals() {
	if d.shuttingDown.Load() {
		return
	}
	d.bumpModalDecl()
	d.refreshAuxWindows()
}

// invalidateModalBody rebuilds the contents of the open dialogs without
// replacing their frames: typing in a dialog field updates its validation
// and preview, but does not rebuild the page or take the layer down.
func (d *desk) invalidateModalBody() {
	if d.win != nil && !d.win.IsDestroyed() {
		d.runOnUI(func() { d.bumpModalBody() }, false)
		return
	}
	d.invalidate()
}

func (d *desk) bumpSidePanel() {
	d.ensureViewSignals()
	d.syncTableSelections()
	d.syncTextSignals()
	d.sidePanelVer.Set(d.sidePanelVer.Get() + 1)
	d.refreshSFTPToolWindows()
}

// updateSidePanel applies file, stat and transfer events to the host-overview
// drawer and open per-host SFTP windows. A real window redraws those panes
// alone; windowless tests rebuild the page as before, because they have no
// frame loop to schedule a frame.
func (d *desk) updateSidePanel(fn func()) {
	if d.win != nil && !d.win.IsDestroyed() {
		d.runOnUI(func() {
			fn()
			d.bumpSidePanel()
		}, false)
		return
	}
	d.update(fn)
}

// updateTransferPane applies a queue change. The transfer list lives in the
// drawer and the host subtitle in the sidebar, so neither enqueueing nor
// finishing a transfer needs to replace the page.
func (d *desk) updateTransferPane(fn func()) {
	if d.win != nil && !d.win.IsDestroyed() {
		d.runOnUI(func() {
			fn()
			d.bumpSidePanel()
			d.bumpNavKeepingCaret()
		}, false)
		return
	}
	d.update(fn)
}

func (d *desk) bumpBatchRun() {
	d.syncTextSignals()
	if d.batchRunVer == nil {
		d.batchRunVer = ui.NewSignal(0)
	}
	d.batchRunVer.Set(d.batchRunVer.Get() + 1)
}

// runRefreshInterval bounds how often task and batch cards rebuild while
// output streams in. The model is updated per event; only the paint is
// coalesced, so logs stay responsive without rebuilding hundreds of rows for
// every line a command prints.
const runRefreshInterval = 80 * time.Millisecond

func (d *desk) scheduleBatchRunBump() {
	if d.batchRunTimer != nil {
		return
	}
	d.batchRunTimer = time.AfterFunc(runRefreshInterval, func() {
		d.runOnUI(func() {
			d.batchRunTimer = nil
			d.bumpBatchRun()
		}, false)
	})
}

// updateBatchRun applies one batch event and redraws the result card only.
func (d *desk) updateBatchRun(fn func()) {
	d.runOnUI(func() {
		fn()
		if d.win == nil {
			d.bumpBatchRun()
			return
		}
		d.scheduleBatchRunBump()
	}, false)
}

// updateBatchStatus is for events that also change a host's connection
// status: the result card follows batchRunVer and the sidebar/overview follow
// the host status signals instead of rebuilding the whole sidebar.
func (d *desk) updateBatchStatus(fn func()) {
	d.runOnUI(func() {
		fn()
		d.bumpBatchRun()
		d.bumpHostStatus()
	}, false)
}

func (d *desk) bumpTaskRun() {
	d.syncTextSignals()
	if d.taskRunVer == nil {
		d.taskRunVer = ui.NewSignal(0)
	}
	d.taskRunVer.Set(d.taskRunVer.Get() + 1)
}

func (d *desk) scheduleTaskRunBump() {
	if d.taskRunTimer != nil {
		return
	}
	d.taskRunTimer = time.AfterFunc(runRefreshInterval, func() {
		d.runOnUI(func() {
			d.taskRunTimer = nil
			d.bumpTaskRun()
		}, false)
	})
}

func (d *desk) updateTaskRun(fn func()) {
	d.runOnUI(func() {
		fn()
		if d.win == nil {
			d.bumpTaskRun()
			return
		}
		d.scheduleTaskRunBump()
	}, false)
}
