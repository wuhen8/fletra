package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
)

// newDeskWithSSHSync is the production constructor. It syncs the local
// OpenSSH config before the window opens; newDesk stays side-effect free for
// tests.
func newDeskWithSSHSync(dir string) (*desk, error) {
	d, err := newDesk(dir)
	if err != nil {
		return nil, err
	}
	d.app.Hub.SetHostKeyPrompt(d.promptHostKey)
	group := strings.TrimSpace(d.settings.SSHConfigGroup)
	if group == "" {
		group = "ssh_config"
		d.settings.SSHConfigGroup = group
		_ = d.app.Store.SetSettings(d.settings)
	}
	_ = d.app.Store.AddGroup(group)
	path := d.settings.SSHConfigPath
	if strings.TrimSpace(path) == "" {
		path = defaultSSHConfigPath()
	}
	if _, err := NewHosts(d.app).SyncSSHConfig(path, group); err == nil {
		d.reloadHosts()
	}
	return d, nil
}
func (d *desk) reloadHosts() {
	hosts := NewHosts(d.app).List()
	if hosts == nil {
		hosts = []HostSummary{}
	}
	d.hosts = hosts
	d.hosts = sortedHosts(d.hosts)
	if d.groupPick != "" && d.groupPick != "选择分组" {
		found := false
		for _, g := range d.hostGroups() {
			if g == d.groupPick {
				found = true
				break
			}
		}
		if !found {
			d.groupPick = ""
		}
	}
	valid := map[string]bool{}
	for _, h := range hosts {
		valid[h.ID] = true
		if d.status[h.ID] == "" {
			if st := d.app.Hub.Status(h.ID); st.Connected {
				d.status[h.ID] = "connected"
			}
		}
	}
	for _, id := range d.hostSelection().Keys() {
		if !valid[id] {
			d.hostSelection().Delete(id)
		}
	}
	d.normalizeSelectionMode()
	d.syncAgentStatuses()
}

func sortedHosts(in []HostSummary) []HostSummary {
	out := append([]HostSummary(nil), in...)
	sort.SliceStable(out, func(i, j int) bool {
		gi, gj := strings.ToLower(out[i].Group), strings.ToLower(out[j].Group)
		if gi != gj {
			return gi < gj
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func (d *desk) host(id string) (HostSummary, bool) {
	for _, h := range d.hosts {
		if h.ID == id {
			return h, true
		}
	}
	if d.app != nil && d.app.Store != nil && d.app.Store.IsTempHost(id) {
		if hc, err := d.app.Store.Host(id); err == nil {
			return d.app.Summary(hc), true
		}
	}
	return HostSummary{}, false
}

func (d *desk) filteredHosts() []HostSummary {
	q := strings.ToLower(strings.TrimSpace(d.search))
	if q == "" {
		return d.hosts
	}
	out := make([]HostSummary, 0, len(d.hosts))
	for _, h := range d.hosts {
		hay := strings.ToLower(h.Name + " " + h.Address + " " + h.Group + " " + h.Username)
		if strings.Contains(hay, q) {
			out = append(out, h)
		}
	}
	return out
}

func (d *desk) hostSelection() *ui.Set[string] {
	if d.selection == nil {
		d.selection = ui.NewSet[string]()
	}
	return d.selection
}

func (d *desk) selectedHosts() []HostSummary {
	var out []HostSummary
	for _, h := range d.hosts {
		if d.hostSelection().Has(h.ID) {
			out = append(out, h)
		}
	}
	return out
}

func (d *desk) selectedIDs() []string {
	out := make([]string, 0, d.hostSelection().Len())
	for _, h := range d.selectedHosts() {
		out = append(out, h.ID)
	}
	return out
}

// hostClickRollback remembers the sidebar selection from before a click, so
// the first click of a double click cannot disturb a batch selection that is
// still being used while its host opens in a terminal.
type hostClickRollback struct {
	id        string
	at        time.Time
	selection []string
	multi     bool
}

func (d *desk) rememberSelectionBeforeClick(id string, now time.Time) {
	d.hostClickBefore = hostClickRollback{id: id, at: now, multi: d.multiSelecting, selection: d.hostSelection().Keys()}
}

func (d *desk) restoreSelectionBeforeDoubleClick(id string, now time.Time) {
	r := d.hostClickBefore
	if r.id != id || now.Sub(r.at) > 800*time.Millisecond {
		return
	}
	d.selection = ui.NewSet(r.selection...)
	d.multiSelecting = r.multi
	d.hostClickBefore = hostClickRollback{}
}

// selectSingleHost highlights one row without entering the multi-select UI.
// A plain click must never open a session; only a double click connects.
func (d *desk) selectSingleHost(id string) {
	d.hostSelection().Clear()
	d.hostSelection().Add(id)
	d.multiSelecting = false
}

func (d *desk) clearHostSelection() {
	d.hostSelection().Clear()
	d.multiSelecting = false
}

func (d *desk) normalizeSelectionMode() {
	if d.hostSelection().Len() == 0 {
		d.multiSelecting = false
	}
}

// openHostPrimary is the row-level "open" action: SSH-like hosts go straight
// to their terminal, while FTP hosts open the file manager. The old empty
// host workspace is still reachable from a terminal's host menu, but it is no
// longer an extra click on the way to a usable session.
// openHostPrimary is used by the row connect button, batch connect and
// double click. Opening a host that already has a live terminal always adds
// another session; it never reuses or merely focuses an existing one.
func (d *desk) openHostPrimary(h HostSummary) {
	if !hostproto.IsFTP(h.Protocol) && d.hostConnected(h.ID) {
		d.openNewHostSession(h.ID)
		return
	}
	d.openHost(h.ID)
	if !hostproto.IsFTP(h.Protocol) {
		d.openTerminal(h.ID)
	}
}

func (d *desk) openHostDoubleClick(h HostSummary) {
	d.openHostPrimary(h)
}

// connectHosts opens every selected host. Each connection keeps its own tab
// and runs independently; the last host becomes the visible tab.
func (d *desk) connectHosts(ids []string) {
	ids = uniqueNonEmptyIDs(ids)
	if len(ids) == 0 {
		return
	}
	hosts := make([]HostSummary, 0, len(ids))
	for _, id := range ids {
		if h, ok := d.host(id); ok {
			hosts = append(hosts, h)
		}
	}
	if len(hosts) == 0 {
		return
	}
	if len(hosts) > 1 {
		d.toast(fmt.Sprintf(L("正在连接 %d 台主机"), len(hosts)))
	}
	for _, h := range hosts {
		d.openHostPrimary(h)
		if d.win == nil {
			d.waitAttemptSettled(d.sessionForHost(h.ID), 5*time.Second)
		}
	}
	d.clearHostSelection()
}

// waitAttemptSettled lets windowless tests wait until the connection attempt
// has applied its UI state. The real UI serializes these callbacks on the
// window event loop, so this wait is only needed when d.win is nil.
func (d *desk) waitAttemptSettled(session string, timeout time.Duration) {
	if d.win != nil {
		return
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if ts := d.terms[session]; ts != nil && ts.attemptSettled.Load() {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

func (d *desk) update(fn func()) {
	d.runOnUI(fn, true)
}

// updateSettingsPage applies a background edit that only the right-hand
// settings panel shows, keeping the native navigation list mounted.
func (d *desk) updateSettingsPage(fn func()) {
	if d.shuttingDown.Load() {
		return
	}
	if d.win != nil && !d.win.IsDestroyed() {
		d.runOnUI(func() {
			fn()
			d.bumpSettingsContent()
			d.refreshAuxWindows()
		}, false)
		return
	}
	d.update(fn)
}

// updateModals applies a background dialog open/close change: it refreshes
// only the persistent dialog host declarations, not the page behind them.
func (d *desk) updateModals(fn func()) {
	if d.shuttingDown.Load() {
		return
	}
	if d.win != nil && !d.win.IsDestroyed() {
		d.runOnUI(func() {
			fn()
			d.bumpModalDecl()
			d.refreshAuxWindows()
		}, false)
		return
	}
	d.update(func() {
		fn()
		d.bumpModalDecl()
		d.refreshAuxWindows()
	})
}

// updateModal applies a background edit inside an open dialog without
// rebuilding the page behind it.
func (d *desk) updateModal(fn func()) {
	if d.shuttingDown.Load() {
		return
	}
	if d.win != nil && !d.win.IsDestroyed() {
		d.runOnUI(func() {
			fn()
			d.bumpModalBody()
		}, false)
		return
	}
	d.update(fn)
}

// updateToast applies a background result that only raises a notice. The
// window's Update callback already drains the pending Toast, so no page,
// sidebar or dialog needs to be rebuilt.
func (d *desk) updateToast(fn func()) {
	d.runOnUI(fn, false)
}

// updateFrame runs fn on the window's thread and lets the frame it asks for
// draw, without rebuilding the view: a terminal scroll or selection only
// changes pixels the terminal canvas draws itself.
func (d *desk) updateFrame(fn func()) {
	d.runOnUI(fn, false)
}

// updatePage applies a background edit that only the current page renders.
func (d *desk) updatePage(fn func()) {
	if d.win != nil && !d.win.IsDestroyed() {
		d.runOnUI(func() {
			fn()
			d.bumpPage()
		}, false)
		return
	}
	d.update(fn)
}

// updatePageAndHeader applies a background edit that changes both the page
// body and the subtitle above it.
func (d *desk) updatePageAndHeader(fn func()) {
	if d.win != nil && !d.win.IsDestroyed() {
		d.runOnUI(func() {
			fn()
			d.bumpHeader()
			d.bumpPage()
		}, false)
		return
	}
	d.update(fn)
}

// updateOutput applies terminal or transfer output. A real window draws a
// frame without rebuilding the page; windowless tests keep the full rebuild
// they always had, because their frame loop is the test itself.
func (d *desk) updateOutput(fn func()) {
	if d.win != nil {
		d.runOnUI(fn, false)
		return
	}
	d.update(fn)
}

// withViewLock guards lazy row and cell builders that MyGo runs during
// layout. A real window lays out on its UI thread; a windowless test drives
// its tester on the test goroutine while background updates arrive under
// uiMu, so those builders must take the same lock.
func (d *desk) withViewLock(fn func()) {
	if d.win != nil || d.uiBuildDepth > 0 {
		fn()
		return
	}
	d.uiMu.Lock()
	d.uiBuildDepth = 1
	defer func() {
		d.uiBuildDepth = 0
		d.uiMu.Unlock()
	}()
	fn()
}

func (d *desk) runOnUI(fn func(), rebuild bool) {
	if d.shuttingDown.Load() {
		return
	}
	// A native Update/Invalidate call can itself panic if AppKit freed the
	// surface underneath a window that is being closed. Recover around the
	// whole entry point, not only the user callback, so that lifetime bug
	// cannot turn into an exit(2) with no stderr in a packaged app.
	defer d.recoverCrash("update.native")
	safe := func() {
		defer d.recoverCrash("update")
		fn()
		// Window.Update runs with the window's ui.Context current, so a
		// background pane refresh can show its toast at once instead of
		// waiting for a later full-page rebuild.
		if d.notice != "" && d.win != nil && !d.win.IsDestroyed() {
			d.showPendingToast()
		}
	}
	// A callback can arrive after the main window closed, while the app is
	// still finishing its auxiliary windows. Posting to that destroyed window
	// can panic inside the native surface; run the callback under uiMu
	// instead, where it is harmless.
	if d.win != nil && !d.win.IsDestroyed() {
		d.win.Update(func() {
			safe()
			if rebuild {
				d.bumpView()
				d.refreshAuxWindows()
			}
		})
		return
	}
	d.uiMu.Lock()
	defer d.uiMu.Unlock()
	if d.shuttingDown.Load() {
		return
	}
	safe()
}

// syncDetachedTitles updates the native title of detached terminal windows
// without rebuilding their views: shells commonly rewrite the title at every
// prompt, and rebuilding an open editor for each of those would disturb it.
func (d *desk) syncDetachedTitles() {
	if d.shuttingDown.Load() {
		return
	}
	for id, dw := range d.detachedTabs {
		if dw == nil || dw.Win == nil || dw.Win.IsDestroyed() {
			continue
		}
		i := d.tabIndex(id)
		if i < 0 || !d.tabs[i].Detached {
			continue
		}
		title := "Fletra — " + d.tabDisplayTitle(d.tabs[i])
		if title == dw.Title {
			continue
		}
		dw.Title = title
		dw.Win.SetTitle(title)
	}
}

// refreshDetachedWindows rebuilds detached terminal views, for the rare case
// where a toast must appear inside one of them. The editor window is left
// alone.
func (d *desk) refreshDetachedWindows() {
	if d.shuttingDown.Load() {
		return
	}
	for _, dw := range d.detachedTabs {
		if dw == nil || dw.Win == nil || dw.Win.IsDestroyed() || dw.Ver == nil {
			continue
		}
		w, ver := dw.Win, dw.Ver
		func() {
			defer d.recoverCrash("window.detached.refresh")
			w.Update(func() { ver.Set(ver.Get() + 1) })
		}()
	}
}

// refreshAuxWindows rebuilds detached terminal windows after state they draw
// changed. The editor window owns its own version signal: rebuilding its
// MyGo editor on every main-window or terminal update remounted the editor
// beneath the keyboard and dropped focus while the user typed.
func (d *desk) refreshAuxWindows() {
	if d.shuttingDown.Load() {
		return
	}
	bump := func(w *mygo.Window, ver *ui.Signal[int], where string) {
		if w == nil || w.IsDestroyed() || ver == nil {
			return
		}
		// A window can be closed between the check and the native call, and
		// a stale surface must never take the whole app down with it.
		defer d.recoverCrash(where)
		w.Update(func() {
			ver.Set(ver.Get() + 1)
		})
	}
	for _, dw := range d.detachedTabs {
		if dw != nil {
			bump(dw.Win, dw.Ver, "window.detached.refresh")
		}
	}
	d.refreshToolWindows()
}

// invalidateEditor refreshes the editor's own window after its model changed
// (a tab opened, a file loaded or saved, a confirmation opened). It deliberately
// does not run for unrelated main-window state: that rebuilt the native editor
// while typing. The in-app fallback paints inside the main window instead.
func (d *desk) invalidateEditor() {
	if d == nil || d.shuttingDown.Load() {
		return
	}
	w := d.editor
	if w == nil {
		return
	}
	if w.Win != nil && !w.Win.IsDestroyed() && w.Ver != nil {
		win, ver := w.Win, w.Ver
		defer d.recoverCrash("window.editor.refresh")
		win.Update(func() {
			ver.Set(ver.Get() + 1)
		})
		return
	}
	if d.win != nil && !d.win.IsDestroyed() {
		d.bumpView()
	}
}

// invalidate asks for one frame after state changed outside an input event,
// such as a native window close. UI input already rebuilds the view.
func (d *desk) invalidate() {
	if d.shuttingDown.Load() {
		return
	}
	// A nil window is the headless Tester path: bumping its version signals
	// is how those tests see the same rebuild a real window gets.
	if d.win == nil || !d.win.IsDestroyed() {
		d.bumpView()
	}
	d.refreshAuxWindows()
}

// bumpNavKeepingCaret refreshes the sidebar without dropping the caret of a
// focused search field. Background transfer and batch updates use it too.
func (d *desk) bumpNavKeepingCaret() {
	d.ensureViewSignals()
	d.syncTextSignals()
	if d.pointerHeld {
		d.bumpPending = true
		return
	}
	d.bumpPending = false
	d.navVer.Set(d.navVer.Get() + 1)
}

// bumpNavList refreshes the sidebar's filtered list while leaving the search
// field itself in place. Rebuilding the whole sidebar on each keystroke
// replaced the focused input and dropped characters typed quickly.
func (d *desk) bumpNavList() {
	d.ensureViewSignals()
	if d.shuttingDown.Load() {
		return
	}
	d.syncTextSignals()
	d.navListVer.Set(d.navListVer.Get() + 1)
}

// bumpHostStatus refreshes the views that render a host's connection state:
// the sidebar list, the overview status cards/table, the page header and the
// open stats drawer. Terminal connection slots follow their own per-session
// connVer signal, so this must not rebuild the page around a live terminal.
func (d *desk) bumpHostStatus() {
	d.ensureViewSignals()
	d.syncTextSignals()
	d.hostStatusVer.Set(d.hostStatusVer.Get() + 1)
	d.bumpNavList()
	if d.screen == screenHost || d.screen == screenTerms {
		d.bumpHeader()
	}
	if d.sidePanel != "" {
		d.bumpSidePanel()
	}
}

// updateHostSignals applies a host-state change on the UI thread and
// refreshes only the views that render host status. It skips the terminal
// repaint that updateHostStatus adds for terminal callbacks.
func (d *desk) updateHostSignals(fn func()) {
	if d.win == nil {
		d.update(fn)
		return
	}
	d.runOnUI(func() {
		fn()
		d.bumpHostStatus()
	}, false)
}

// bumpTermConn wakes a terminal's connection slot only in a real window.
// Windowless test callbacks run on background goroutines; writing MyGo
// signals there races with a Tester frame that is laying out the reactive
// tree. Tests always rebuild or build their view explicitly.
func (d *desk) bumpTermConn(ts *termState) {
	if d.win == nil || ts == nil {
		return
	}
	ts.bumpConn()
}

// updateHostStatus applies a host connection-state change on the UI thread.
// The terminal slot follows ts.connVer, existing canvases repaint in place,
// and detached windows rebuild only because connection changes are rare and
// their banner/canvas state can switch with the same callback.
func (d *desk) updateHostStatus(fn func()) {
	if d.win == nil {
		d.update(fn)
		return
	}
	d.runOnUI(func() {
		fn()
		d.bumpHostStatus()
		for _, ts := range d.allTermStates() {
			if ts != nil && ts.handle.Valid() {
				ts.handle.Repaint()
			}
		}
		d.refreshDetachedWindows()
	}, false)
}

// invalidatePageAndHeader refreshes the current page and the header subtitle
// that summarizes it (draft flow, task flow or selected host count).
func (d *desk) invalidatePageAndHeader() {
	d.bumpHeader()
	d.invalidatePage()
}

// bumpHeader refreshes only the page header (for example the live draft name
// while typing). The page below keeps its focused input alive.
func (d *desk) bumpHeader() {
	d.ensureViewSignals()
	if d.shuttingDown.Load() {
		return
	}
	d.syncTextSignals()
	d.headerVer.Set(d.headerVer.Get() + 1)
}

// invalidatePage refreshes the page below the header without rebuilding the
// sidebar or the tab strip. Settings controls use it: they change the page
// they live on and nothing to its left.
func (d *desk) invalidatePage() {
	if d.shuttingDown.Load() {
		return
	}
	if d.win != nil && !d.win.IsDestroyed() {
		// Settings, flow and task editing live in their own native windows;
		// their state changes must not rebuild the terminal page behind them.
		if d.refreshToolWindows() {
			return
		}
		d.bumpPage()
	}
	d.refreshAuxWindows()
}

func (d *desk) bumpPage() {
	d.ensureViewSignals()
	d.syncTextSignals()
	if d.pointerHeld {
		d.bumpPending = true
		return
	}
	d.pageVer.Set(d.pageVer.Get() + 1)
}

// invalidateTerminalFrames drops the terminal row bitmap cache for every open
// terminal. Tab switches and window focus changes use it so the first frame
// after a surface change repaints the terminal instead of compositing row
// canvases whose GPU textures may be stale.
func (d *desk) invalidateTerminalFrames() {
	for _, ts := range d.terms {
		ts.invalidateFrame()
	}
	for _, ls := range d.locals {
		if ls != nil && ls.Term != nil {
			ls.Term.invalidateFrame()
		}
	}
}

// releaseTerminalFrames drops the row canvases while the app is not visible.
// Releasing, rather than only marking them dirty, is what survives a GPU
// surface that macOS discarded while the app was in the background: the next
// activation builds fresh canvases and paints them in full, instead of
// compositing the old textures once and leaving the terminal garbled until a
// click forces another repaint.
func (d *desk) releaseTerminalFrames() {
	if d == nil || d.shuttingDown.Load() {
		return
	}
	for _, ts := range d.terms {
		ts.releaseFrameCache()
	}
	for _, ls := range d.locals {
		if ls != nil && ls.Term != nil {
			ls.Term.releaseFrameCache()
		}
	}
}

// invalidateTerminalView is the one path native window events use. It guards
// against a window surface that AppKit has already freed (the first responder
// warning macOS logs during a restored window is the same lifetime hazard),
// and repaints once more after the compositor has put the window back on
// screen. The first invalidation can be consumed by an offscreen frame while
// the window is still hidden; that frame clears the dirty flag and the next
// visible frame composites the stale row textures, which is the occasional
// garbled terminal the user sees until a click repaints it.
func (d *desk) invalidateTerminalView(where string) {
	if d == nil {
		return
	}
	defer d.recoverCrash(where)
	if d.shuttingDown.Load() {
		return
	}
	d.repaintTerminalSurfaces()
	d.scheduleTerminalRepaintBurst()
}

// repaintTerminalSurfaces drops every terminal's cached row bitmaps and asks
// each existing window to draw. Auxiliary windows are invalidated, not rebuilt:
// a focus or activation event must never remount the editor or detached
// terminal beneath the keyboard.
func (d *desk) repaintTerminalSurfaces() {
	if d == nil || d.shuttingDown.Load() {
		return
	}
	d.invalidateTerminalFrames()
	if d.win != nil && !d.win.IsDestroyed() {
		d.bumpView()
	}
	if w := d.editor; w != nil && w.Win != nil && !w.Win.IsDestroyed() {
		func() {
			defer d.recoverCrash("window.editor.repaint")
			w.Win.Invalidate()
		}()
	}
	for _, dw := range d.detachedTabs {
		if dw == nil || dw.Win == nil || dw.Win.IsDestroyed() {
			continue
		}
		func() {
			defer d.recoverCrash("window.detached.repaint")
			dw.Win.Invalidate()
		}()
	}
}

// scheduleTerminalRepaintBurst queues two post-activation repaints. The delay
// is deliberately small: it must land after AppKit has ordered the window in
// and drawn its first visible frame, but before the user notices stale glyphs.
func (d *desk) scheduleTerminalRepaintBurst() {
	for _, delay := range []time.Duration{120 * time.Millisecond, 480 * time.Millisecond} {
		time.AfterFunc(delay, func() {
			d.runOnUI(func() {
				if d == nil || d.shuttingDown.Load() {
					return
				}
				d.repaintTerminalSurfaces()
			}, false)
		})
	}
}

// terminalFrameCacheBudget bounds the row bitmaps kept for terminals that are
// not on screen. One 4K terminal's rows are about one full-screen RGBA bitmap;
// without a budget, a user who leaves many tabs open keeps one such bitmap per
// tab alive. Visible terminals are never released, even above the budget.
const terminalFrameCacheBudget int64 = 96 << 20
