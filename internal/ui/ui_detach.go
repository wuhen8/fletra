package ui

import (
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// detachedTabWindow is one terminal tab living in its own native window. The
// tab stays in d.tabs with Detached set, so the session, transfer panel and
// quit accounting keep working exactly as they do for a docked tab.
type detachedTabWindow struct {
	TabID    string
	Title    string
	Win      *mygo.Window
	Closing  bool
	MergeSeq int
	ReadyAt  time.Time
}

// detachTabAt detaches a host or local terminal. x and y are pointer
// coordinates in the main content; a negative pair means "no drag position"
// and places the new window beside the main one.
func (d *desk) detachTabAt(tabID string, x, y float32) bool {
	if d.shuttingDown {
		return false
	}
	i := d.tabIndex(tabID)
	if i < 0 {
		return false
	}
	tab := d.tabs[i]
	if tab.Detached || (tab.Kind != "host" && tab.Kind != "local") {
		return false
	}
	if d.detachedTabs == nil {
		d.detachedTabs = map[string]*detachedTabWindow{}
	}
	if d.detachedTabs[tabID] != nil {
		return false
	}
	d.clearDetachedMergePreview("")
	wasActive := d.activeTabID() == tabID
	d.tabs[i].Detached = true
	d.createDetachedTabWindow(d.tabs[i], x, y)
	if wasActive {
		d.activateMainNeighbor(tabID)
	}
	d.invalidate()
	return true
}

func (d *desk) createDetachedTabWindow(tab workTab, x, y float32) *detachedTabWindow {
	title := "Fletra — " + d.tabDisplayTitle(tab)
	winW, winH := 980, 680
	px, py := detachedWindowPosition(d, x, y, winW, winH)
	dw := &detachedTabWindow{TabID: tab.ID, Title: title, ReadyAt: time.Now().Add(600 * time.Millisecond)}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     title,
		Width:     winW,
		Height:    winH,
		MinWidth:  520,
		MinHeight: 320,
		X:         px,
		Y:         py,
		Opacity:   0.01,
		Content:   ui.View(func() { d.detachedTabView(tab.ID) }),
	})
	dw.Win = win
	d.detachedTabs[tab.ID] = dw
	win.OnClose(func(e *mygo.CloseEvent) {
		if dw.Closing || d.shuttingDown {
			return
		}
		// Closing a detached window must not destroy a live shell by
		// accident: it merges the tab back into the main window, where the
		// normal tab close button and confirmation live.
		e.PreventDefault()
		d.reattachDetached(tab.ID)
	})
	win.OnClosed(func() {
		if d.detachedTabs[tab.ID] == dw {
			delete(d.detachedTabs, tab.ID)
		}
		dw.Win = nil
	})
	win.OnFocus(func() {
		if ts := d.detachedTermState(tab.ID); ts != nil {
			ts.wantFocus = true
		}
		d.invalidateTerminalView("detached.focus")
	})
	win.OnShow(func() { d.invalidateTerminalView("detached.show") })
	win.OnRestore(func() { d.invalidateTerminalView("detached.restore") })
	win.OnHide(func() { d.invalidateTerminalView("detached.hide") })
	win.OnMove(func() {
		d.updateDetachedMergePreview(dw)
		d.scheduleDetachedMerge(dw)
	})
	win.Show()
	win.Focus()
	d.animateDetachedWindowIn(dw)
	// The user can move the window over the strip during the intro, before
	// ReadyAt: re-check once the intro is over instead of waiting for a move
	// that may never come.
	time.AfterFunc(time.Until(dw.ReadyAt)+20*time.Millisecond, func() {
		mygo.RunOnMain(func() {
			if d.shuttingDown || dw.Closing || d.detachedTabs[tab.ID] != dw {
				return
			}
			d.updateDetachedMergePreview(dw)
			if d.detachedOverMainTabs(dw) {
				d.scheduleDetachedMerge(dw)
			}
		})
	})
	return dw
}

func detachedWindowPosition(d *desk, x, y float32, winW, winH int) (int, int) {
	if d.win == nil {
		return 140, 120
	}
	r := d.win.ContentBounds()
	if r.Width <= 0 || r.Height <= 0 {
		return 140, 120
	}
	if x < 0 || y < 0 {
		return r.X + 90, r.Y + 120
	}
	px := r.X + int(x) - 120
	py := r.Y + int(y) - 28
	// Keep a new detached window clear of the main tab strip so creating
	// one does not immediately look like a drag-back.
	if py < r.Y+96 {
		py = r.Y + 96
	}
	// Dropping near the screen edge must not create a mostly off-screen
	// window. Clamp into the work area under the drop point, keeping the
	// window fully visible on multi-monitor setups too.
	dropX, dropY := r.X+int(x), r.Y+int(y)
	px, py = clampDetachedPosition(px, py, winW, winH, dropX, dropY)
	return px, py
}

func clampDetachedPosition(px, py, winW, winH, dropX, dropY int) (int, int) {
	displays := mygo.Screen.Displays()
	if len(displays) == 0 {
		return px, py
	}
	wa := displays[0].WorkArea
	if wa.Width <= 0 || wa.Height <= 0 {
		wa = displays[0].Bounds
	}
	for _, d := range displays {
		if dropX >= d.Bounds.X && dropX < d.Bounds.X+d.Bounds.Width &&
			dropY >= d.Bounds.Y && dropY < d.Bounds.Y+d.Bounds.Height {
			wa = d.WorkArea
			if wa.Width <= 0 || wa.Height <= 0 {
				wa = d.Bounds
			}
			break
		}
	}
	return clampDetachedToWorkArea(px, py, winW, winH, wa)
}

// clampDetachedToWorkArea leaves room for the native frame so the window
// manager's title bar and border stay on screen, not just the client area.
func clampDetachedToWorkArea(px, py, winW, winH int, wa mygo.Rectangle) (int, int) {
	if wa.Width <= 0 || wa.Height <= 0 {
		return px, py
	}
	const frameW, frameH = 12, 32
	if px+winW+frameW > wa.X+wa.Width {
		px = wa.X + wa.Width - winW - frameW
	}
	if py+winH+frameH > wa.Y+wa.Height {
		py = wa.Y + wa.Height - winH - frameH
	}
	if px < wa.X {
		px = wa.X
	}
	if py < wa.Y {
		py = wa.Y
	}
	return px, py
}

func (d *desk) activateMainNeighbor(tabID string) {
	idx := d.tabIndex(tabID)
	for i := idx - 1; i >= 0; i-- {
		if !d.tabs[i].Detached {
			d.activateTab(d.tabs[i])
			return
		}
	}
	for i := idx + 1; i < len(d.tabs); i++ {
		if !d.tabs[i].Detached {
			d.activateTab(d.tabs[i])
			return
		}
	}
	d.goOverview()
}

func (d *desk) detachedTermState(tabID string) *termState {
	i := d.tabIndex(tabID)
	if i < 0 {
		return nil
	}
	tab := d.tabs[i]
	if tab.Kind != "host" {
		return nil
	}
	return d.terms[tabSession(tab)]
}

func (d *desk) detachedForHost(hostID string) *detachedTabWindow {
	for _, dw := range d.detachedTabs {
		if dw == nil || dw.Closing {
			continue
		}
		i := d.tabIndex(dw.TabID)
		if i >= 0 && d.tabs[i].Kind == "host" && d.tabs[i].HostID == hostID {
			return dw
		}
	}
	return nil
}

// focusDetachedHost brings a host's detached window forward when the host has
// no docked tab. It is used by openHost so clicking the host in the sidebar
// does not create a second shell for the same session.
func (d *desk) focusDetachedHost(hostID string) bool {
	if d.firstHostTab(hostID) != nil {
		return false
	}
	dw := d.detachedForHost(hostID)
	if dw == nil || dw.Win == nil {
		return false
	}
	dw.Win.Show()
	dw.Win.Focus()
	return true
}

func (d *desk) reattachDetached(tabID string) {
	i := d.tabIndex(tabID)
	if i < 0 {
		return
	}
	dw := d.detachedTabs[tabID]
	if dw != nil && dw.Closing {
		return
	}
	// Keep this window's hover dim as the fade-out start: restoring opacity
	// first would flash it back to full before it disappears. If another
	// window owned the preview, release that one instead.
	if d.detachedMergeTab != "" && d.detachedMergeTab != tabID {
		d.clearDetachedMergePreview(d.detachedMergeTab)
	}
	if d.detachedMergeTab == tabID {
		d.detachedMergeTab = ""
	}
	// Put the tab back into the strip at once so the user sees where it
	// lands while the native window fades away.
	d.tabs[i].Detached = false
	d.invalidate()
	finish := func() {
		if dw != nil {
			dw.Closing = true
			if d.detachedTabs[tabID] == dw {
				delete(d.detachedTabs, tabID)
			}
			if dw.Win != nil {
				dw.Win.Close()
			}
		}
		if j := d.tabIndex(tabID); j >= 0 {
			d.activateTab(d.tabs[j])
		}
		if d.win != nil {
			d.win.Show()
			d.win.Focus()
		}
		d.invalidate()
	}
	if dw == nil || d.shuttingDown || dw.Win == nil || dw.Win.IsDestroyed() {
		finish()
		return
	}
	dw.Closing = true
	d.animateDetachedWindowOut(dw, finish)
}

func (d *desk) closeDetachedForTab(tabID string) {
	d.clearDetachedMergePreview(tabID)
	dw := d.detachedTabs[tabID]
	if dw == nil {
		return
	}
	dw.Closing = true
	delete(d.detachedTabs, tabID)
	if dw.Win != nil {
		dw.Win.Close()
	}
}

// detachedMergeDelay is short enough to feel decisive, but long enough for
// the landing slot to register visually before the window fades away.
const detachedMergeDelay = 320 * time.Millisecond

func (d *desk) scheduleDetachedMerge(dw *detachedTabWindow) {
	if dw == nil || dw.Closing || time.Now().Before(dw.ReadyAt) {
		return
	}
	dw.MergeSeq++
	seq := dw.MergeSeq
	time.AfterFunc(detachedMergeDelay, func() {
		mygo.RunOnMain(func() {
			if dw.Closing || d.detachedTabs[dw.TabID] != dw || dw.MergeSeq != seq {
				return
			}
			if d.detachedOverMainTabs(dw) {
				d.reattachDetached(dw.TabID)
			} else {
				d.clearDetachedMergePreview(dw.TabID)
			}
		})
	})
}

// updateDetachedMergePreview shows the tab's landing slot in the main strip
// while its window hovers over the tab bar, so the merge target is visible
// before the pointer is released. The window itself dims a little so the
// strip underneath is not completely hidden by a full-size terminal window.
func (d *desk) updateDetachedMergePreview(dw *detachedTabWindow) {
	if dw == nil || dw.Closing || time.Now().Before(dw.ReadyAt) {
		return
	}
	if !d.detachedOverMainTabs(dw) {
		if dw != nil {
			d.clearDetachedMergePreview(dw.TabID)
		}
		return
	}
	if d.detachedMergeTab == dw.TabID {
		d.setDetachedHoverOpacity(dw)
		return
	}
	if d.detachedMergeTab != "" {
		d.clearDetachedMergePreview(d.detachedMergeTab)
	}
	d.detachedMergeTab = dw.TabID
	d.setDetachedHoverOpacity(dw)
	d.invalidate()
}

const detachedHoverOpacity = 0.78

func (d *desk) setDetachedHoverOpacity(dw *detachedTabWindow) {
	if dw != nil && dw.Win != nil && !dw.Win.IsDestroyed() {
		dw.Win.SetOpacity(detachedHoverOpacity)
	}
}

func (d *desk) clearDetachedMergePreview(tabID string) {
	if d.detachedMergeTab == "" || (tabID != "" && d.detachedMergeTab != tabID) {
		return
	}
	target := tabID
	if target == "" {
		target = d.detachedMergeTab
	}
	d.detachedMergeTab = ""
	if dw := d.detachedTabs[target]; dw != nil && dw.Win != nil && !dw.Win.IsDestroyed() && !dw.Closing {
		dw.Win.SetOpacity(1)
	}
	d.invalidate()
}

func easeOutCubic(t float64) float64 {
	u := 1 - t
	return 1 - u*u*u
}

// animateDetachedWindowIn gives a torn-off tab the missing visual handoff:
// the native window fades and settles into place instead of appearing as a
// hard rectangle. The delay is covered by ReadyAt, so the motion cannot
// trigger the drag-back merge.
func (d *desk) animateDetachedWindowIn(dw *detachedTabWindow) {
	if dw == nil || dw.Win == nil || dw.Win.IsDestroyed() {
		return
	}
	win := dw.Win
	target := win.Bounds()
	if target.Width <= 0 || target.Height <= 0 {
		// Do not leave a valid window stuck at the invisible intro opacity.
		win.SetOpacity(1)
		return
	}
	start := target
	start.Y += 8
	win.SetBounds(start)
	win.SetOpacity(0)
	started := time.Now()
	const duration = 150 * time.Millisecond
	var step func()
	step = func() {
		mygo.RunOnMain(func() {
			if dw.Win != win || dw.Closing || win.IsDestroyed() {
				return
			}
			p := float64(time.Since(started)) / float64(duration)
			if p >= 1 {
				win.SetBounds(target)
				win.SetOpacity(1)
				return
			}
			e := easeOutCubic(p)
			b := target
			b.Y = start.Y + int(float64(target.Y-start.Y)*e)
			win.SetBounds(b)
			win.SetOpacity(0.04 + 0.96*e)
			time.AfterFunc(16*time.Millisecond, step)
		})
	}
	step()
}

// animateDetachedWindowOut fades the native window while the tab has already
// landed in the strip; closing it only after the fade avoids a hard cut.
func (d *desk) animateDetachedWindowOut(dw *detachedTabWindow, done func()) {
	if dw == nil || dw.Win == nil || dw.Win.IsDestroyed() {
		done()
		return
	}
	win := dw.Win
	from := win.Opacity()
	if from <= 0 {
		from = 1
	}
	started := time.Now()
	const duration = 110 * time.Millisecond
	var step func()
	step = func() {
		mygo.RunOnMain(func() {
			if dw.Win != win || win.IsDestroyed() {
				done()
				return
			}
			p := float64(time.Since(started)) / float64(duration)
			if p >= 1 {
				win.SetOpacity(0)
				done()
				return
			}
			win.SetOpacity(from * (1 - easeOutCubic(p)))
			time.AfterFunc(16*time.Millisecond, step)
		})
	}
	step()
}

// detachedOverMainTabs is the drag-back target: the detached window's top
// edge is over the main window's tab strip. A short dwell in
// scheduleDetachedMerge keeps merely passing across the top from merging.
func (d *desk) detachedOverMainTabs(dw *detachedTabWindow) bool {
	if d.win == nil || dw == nil || dw.Win == nil {
		return false
	}
	if !d.win.IsVisible() || d.win.IsMinimized() {
		return false
	}
	main := d.win.ContentBounds()
	b := dw.Win.Bounds()
	if main.Width <= 0 || main.Height <= 0 || b.Width <= 0 || b.Height <= 0 {
		return false
	}
	const tabStripH = 58
	if b.Y < main.Y-44 || b.Y > main.Y+tabStripH {
		return false
	}
	return b.X < main.X+main.Width-48 && b.X+b.Width > main.X+48
}

func (d *desk) detachedTabView(tabID string) {
	applyModernTheme(d.settings.Theme)
	d.showPendingToast()
	i := d.tabIndex(tabID)
	if i < 0 || !d.tabs[i].Detached {
		return
	}
	tab := d.tabs[i]
	dw := d.detachedTabs[tabID]
	if dw != nil && dw.Win != nil {
		title := "Fletra — " + d.tabDisplayTitle(tab)
		if title != dw.Title {
			dw.Title = title
			dw.Win.SetTitle(title)
		}
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			d.detachedTerminalBody(tab)
		})
	})
	d.pastePromptView()
	d.confirmView()
}

func (d *desk) detachedTerminalBody(tab workTab) {
	switch tab.Kind {
	case "host":
		ts := d.terms[tabSession(tab)]
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ts == nil {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(L("终端尚未打开")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(6)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ts.err != "" {
				// TODO(mygo 1.0): .Background(s.Palette.Danger.Alpha(0.08)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(s.Palette.Danger.Alpha(0.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Padding(7, 9), s.Gap(7), s.Align(s.Center), s.Radius(8), s.Background(s.Palette.
					Danger.Alpha(0.08)), s.BorderWidth(1), s.BorderColor(s.Palette.
					Danger.Alpha(0.25))).Children(func() {
					ui.Icon(iconAlert).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Danger))
					ui.Text(ts.err).Style(s.FontSize(10), s.TextColor(s.Palette.Danger), s.Grow(1), s.MaxLines(2))
					ui.Button(L("重连")).OnClick(func() {
						d.reconnectTab(tab)
					})
				})
			}
			canvas := d.detachedHostCanvas(tab, ts)
			if ts.wantFocus && ts.shellWriter() != nil {
				ts.wantFocus = false
				// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
				canvas.Focus()
			}
		})
	case "local":
		ls := d.locals[tab.HostID]
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ls == nil || ls.Term == nil {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(L("本地终端尚未启动")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(6)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ls.Err != "" {
				// TODO(mygo 1.0): .Background(s.Palette.Danger.Alpha(0.08)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(s.Palette.Danger.Alpha(0.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Padding(7, 9), s.Gap(7), s.Align(s.Center), s.Radius(8), s.Background(s.Palette.
					Danger.Alpha(0.08)), s.BorderWidth(1), s.BorderColor(s.Palette.
					Danger.Alpha(0.25))).Children(func() {
					ui.Icon(iconAlert).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Danger))
					ui.Text(ls.Err).Style(s.FontSize(10), s.TextColor(s.Palette.Danger), s.Grow(1), s.MaxLines(2))
					ui.Button(L("重试")).OnClick(func() {
						d.startLocalSession(ls)
					})
				})
			}
			canvas := d.detachedLocalCanvas(tab, ls, ls.Term)
			if ls.Term.wantFocus && d.localSessionRunning(ls) {
				ls.Term.wantFocus = false
				// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
				canvas.Focus()
			}
		})
	}
}

// detachedHostMenuFor puts the merge action first: a detached window has no
// custom title bar, so its terminal context menu is where the tab goes home.
func (d *desk) detachedHostMenuFor(m *ui.Menu, tab workTab) {
	m.Item(L("合并回主窗口")).OnClick(func() {
		d.reattachDetached(tab.ID)
	})
	m.Separator()
	d.terminalOptionsMenuFor(m, tab.HostID, tabSession(tab))
}

func (d *desk) detachedLocalMenuFor(m *ui.Menu, tab workTab, ls *localSession) {
	m.Item(L("合并回主窗口")).OnClick(func() {
		d.reattachDetached(tab.ID)
	})
	m.Separator()
	d.localTerminalMenuFor(m, ls)
}

func (d *desk) detachedHostCanvas(tab workTab, ts *termState) ui.Element {
	hostID := tab.HostID
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
	// TODO(mygo 1.0): InputMethod is gone: el.TextInputClient(client), or el.TextClient(tc)
	// TODO(mygo 1.0): TextCaret is gone: the text client reports its caret (el.TextInputClient, el.TextClient)
	canvas := ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Cursor(s.CursorText), s.Background(terminalSurface)).Focusable().FocusRing(false).
		Label(L("主机终端 ") + hostSummaryOr(d, hostID).Name).
		TextCaret(ts.inputCaret()).InputMethod(!d.settings.TerminalDisableIME).
		Bind(&ts.handle).
		Draw(func(p *ui.Painter, r ui.Rect) {
			d.drawTerminalLocked(p, r, ts, ts.handle.Focused())
		}).
		OnClick(func() {
			ts.handle.Focus()
		}).
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown {
				if ev.Button == 1 {
					if d.settings.RightClickPaste && ts.shellWriter() != nil {
						ts.handle.Focus()
						d.pasteTerminal(ts)
						return true
					}
					return false
				}
				if ev.Button != 0 {
					return false
				}
				ts.handle.Focus()
			}
			d.terminalInput(ts, ev)
			return true
		})
	canvas.PopoverMenu(func(m *ui.Menu) { d.detachedHostMenuFor(m, tab) })
	return canvas
}

func (d *desk) detachedLocalCanvas(tab workTab, ls *localSession, ts *termState) ui.Element {
	running := d.localSessionRunning(ls)
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
	// TODO(mygo 1.0): InputMethod is gone: el.TextInputClient(client), or el.TextClient(tc)
	// TODO(mygo 1.0): TextCaret is gone: the text client reports its caret (el.TextInputClient, el.TextClient)
	canvas := ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Cursor(s.CursorText), s.Background(terminalSurface)).Focusable().FocusRing(false).
		Label(L("本地终端 ") + filepathBase(ls.ShellPath)).
		TextCaret(ts.inputCaret()).InputMethod(!d.settings.TerminalDisableIME).
		Bind(&ts.handle).
		Draw(func(p *ui.Painter, r ui.Rect) {
			d.drawTerminalLocked(p, r, ts, ts.handle.Focused())
		}).
		OnClick(func() {
			ts.handle.Focus()
		}).
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown {
				if ev.Button == 1 {
					if d.settings.RightClickPaste && running {
						ts.handle.Focus()
						d.pasteTerminal(ts)
						return true
					}
					return false
				}
				if ev.Button != 0 {
					return false
				}
				ts.handle.Focus()
			}
			d.localTerminalInput(ls, ts, ev)
			return true
		})
	canvas.PopoverMenu(func(m *ui.Menu) { d.detachedLocalMenuFor(m, tab, ls) })
	return canvas
}
