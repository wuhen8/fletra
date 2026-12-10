package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
)

type workTab struct {
	ID     string
	Kind   string // host, local, batch
	HostID string
	Title  string
	// Detached tabs stay in d.tabs so the session, close prompts and quit
	// accounting keep working, but their content lives in a native window
	// instead of the main tab strip.
	Detached bool
	// Session keys the terminal state. The first session of a host uses
	// its HostID; extra tabs use their own tab ID so each keeps a separate
	// shell while sharing one SSH connection and SFTP panel.
	Session string
}

// tabDragState tracks the pointer press that may reorder the tab strip. The
// tabs keep stable keys, so a chip pressed at one index stays the drag target
// after it moves to another index.
type tabDragState struct {
	id       string
	startX   float32
	startY   float32
	grabX    float32
	grabY    float32
	pointerX float32
	pointerY float32
	rect     ui.Rect
	active   bool
	outside  bool
}

// tabSpring gives reordered chips a short, slightly soft glide instead of
// snapping between slots. Colors and shadows share it so the dragged chip
// lifts and settles with the same motion.
var tabSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.06}}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
var tabTransition = ui.ElementTransition{
	Animation: &tabSpring, Position: true, Colors: true, Shadows: true,
	// A tab entering the strip drops in with a soft fade; one leaving,
	// as it is torn into a native window, lifts away in place. Reordering
	// still uses the spring above, so the strip glides instead of snapping.
	Enter:        &ui.Motion{Y: 5, Scale: 0.97},
	Exit:         &ui.Motion{Y: -4, Scale: 0.97},
	ExitDuration: 150 * time.Millisecond,
}

// tabChipRect returns the last painted rectangle of a chip. Paint runs after
// layout, so the pointer handlers see positions already updated by a live
// reorder, unlike Bounds read during the next build.
func (d *desk) tabChipRect(id string) ui.Rect {
	return d.tabRects[id]
}

func (d *desk) ensureTab(t workTab) {
	if t.Session == "" {
		t.Session = t.HostID
	}
	for i := range d.tabs {
		if d.tabs[i].ID == t.ID {
			d.tabs[i].Title = t.Title
			return
		}
	}
	d.tabs = append(d.tabs, t)
}

func (d *desk) ensureHostTab(id string) {
	h := hostSummaryOr(d, id)
	d.ensureTab(workTab{ID: "host:" + id, Kind: "host", HostID: id, Title: h.Name, Session: id})
}

func tabSession(t workTab) string {
	if t.Session != "" {
		return t.Session
	}
	return t.HostID
}

func (d *desk) hostTabForSession(session string) *workTab {
	for i := range d.tabs {
		if d.tabs[i].Kind == "host" && tabSession(d.tabs[i]) == session {
			return &d.tabs[i]
		}
	}
	return nil
}

func (d *desk) firstHostTab(hostID string) *workTab {
	for i := range d.tabs {
		if d.tabs[i].Kind == "host" && d.tabs[i].HostID == hostID && !d.tabs[i].Detached {
			return &d.tabs[i]
		}
	}
	return nil
}

func (d *desk) anyHostTab(hostID string) bool {
	for i := range d.tabs {
		if d.tabs[i].Kind == "host" && d.tabs[i].HostID == hostID {
			return true
		}
	}
	return false
}

func (d *desk) currentHostTab() *workTab {
	if tab := d.hostTabForSession(d.currentSession); tab != nil && !tab.Detached && tab.HostID == d.current {
		return tab
	}
	return d.firstHostTab(d.current)
}

func (d *desk) sessionForHost(hostID string) string {
	if d.current == hostID && d.currentSession != "" {
		if tab := d.hostTabForSession(d.currentSession); tab != nil && !tab.Detached && tab.HostID == hostID {
			return d.currentSession
		}
	}
	if tab := d.firstHostTab(hostID); tab != nil {
		return tabSession(*tab)
	}
	return hostID
}

// openNewHostSession adds another tab to a host that is already connected.
// Every session opens its own SSH connection, authenticates independently and
// keeps its own PTY, emulator, status and SFTP panel.
func (d *desk) openNewHostSession(hostID string) {
	h := hostSummaryOr(d, hostID)
	base := "host:" + hostID
	id, n := base, 1
	for d.tabIndex(id) >= 0 {
		n++
		id = fmt.Sprintf("%s#%d", base, n)
	}
	title := h.Name
	count := 0
	for i := range d.tabs {
		if d.tabs[i].Kind == "host" && d.tabs[i].HostID == h.ID {
			count++
		}
	}
	if count > 0 {
		title = fmt.Sprintf("%s · %d", h.Name, count+1)
	}
	d.ensureTab(workTab{ID: id, Kind: "host", HostID: hostID, Title: title, Session: id})
	d.section = "hosts"
	d.screen = screenHost
	d.termFocus = "host"
	d.current = hostID
	d.currentSession = id
	d.lastTermTab = id
	d.ensureHostTab(hostID)
	d.switchSidePanelTo(id)
	d.resetFilePanelForSession(id, hostID)
	if d.sidePanel == sidePanelFiles && !d.tempTargetWaiting(hostSummaryOr(d, hostID)) {
		d.loadFiles(hostID, d.filesDir)
	}
	d.openTerminalInSession(hostID, id)
}

// termTabTitle prefers the terminal's OSC 0/2 title and appends OSC 9;4
// progress the way Windows Terminal shows it on a tab.
func termTabTitle(ts *termState, fallback string) string {
	title := fallback
	if ts.title != "" {
		title = ts.title
	}
	if ts.progressState != 0 {
		switch {
		case ts.progressPct >= 0:
			return fmt.Sprintf("%s %d%%", title, ts.progressPct)
		case ts.progressState == 3:
			return title + " …"
		}
	}
	return title
}

// tabDisplayTitle lets a remote program name its own tab through OSC 0/2,
// falling back to the host or local session name.
func (d *desk) tabDisplayTitle(tab workTab) string {
	switch tab.Kind {
	case "host":
		if ts := d.terms[tabSession(tab)]; ts != nil {
			return termTabTitle(ts, tab.Title)
		}
	case "local":
		if ls := d.locals[tab.HostID]; ls != nil && ls.Term != nil {
			return termTabTitle(ls.Term, tab.Title)
		}
	}
	return tab.Title
}

func (d *desk) ensureLocalTab(id, title string) {
	if id == "" {
		id = "local:1"
	}
	if title == "" {
		title = L("本地终端")
	}
	d.ensureTab(workTab{ID: id, Kind: "local", HostID: id, Title: title})
}

func (d *desk) ensureBatchTab() {
	d.ensureTab(workTab{ID: "batch", Kind: "batch", Title: L("批量操作")})
}

func (d *desk) removeTab(id string) {
	for i := range d.tabs {
		if d.tabs[i].ID == id {
			d.tabs = append(d.tabs[:i], d.tabs[i+1:]...)
			d.forgetTabChrome(id)
			return
		}
	}
}

func (d *desk) forgetTabChrome(id string) {
	delete(d.tabRects, id)
	if d.tabDrag.id == id {
		d.tabDrag = tabDragState{}
	}
}

func (d *desk) activeTabID() string {
	switch d.screen {
	case screenHost:
		if tab := d.currentHostTab(); tab != nil {
			return tab.ID
		}
		return "host:" + d.current
	case screenTerms:
		if d.termFocus == "local" && d.currentLocal != "" {
			return d.currentLocal
		}
		if tab := d.currentHostTab(); tab != nil {
			return tab.ID
		}
		return "host:" + d.current
	case screenLocal:
		return d.currentLocal
	case screenBatch:
		return "batch"
	case screenSettings:
		return "settings"
	default:
		return ""
	}
}

func (d *desk) hostTabs() []workTab {
	out := make([]workTab, 0, len(d.tabs))
	for _, t := range d.tabs {
		if t.Kind != "host" {
			continue
		}
		if h, ok := d.host(t.HostID); ok && hostproto.IsFTP(h.Protocol) {
			continue
		}
		out = append(out, t)
	}
	return out
}

// mainTabs are the tabs the main window owns. Detached tabs keep their
// position in d.tabs for session and quit accounting, but their terminal is
// painted by their own native window.
func (d *desk) mainTabs() []workTab {
	out := make([]workTab, 0, len(d.tabs))
	for _, t := range d.tabs {
		if !t.Detached {
			out = append(out, t)
		}
	}
	return out
}

func (d *desk) hasMainTabs() bool {
	for _, t := range d.tabs {
		if !t.Detached {
			return true
		}
	}
	return false
}

func (d *desk) activateTab(t workTab) {
	if t.Detached {
		if dw := d.detachedTabs[t.ID]; dw != nil && dw.Win != nil {
			dw.Win.Show()
			dw.Win.Focus()
		}
		return
	}
	// Switching tabs replaces the terminal canvas the window shows. Repaint
	// the rows of the target terminal instead of trusting a cache that was
	// built while the tab was hidden.
	d.invalidateTerminalFrames()
	defer d.trimTerminalFrameCaches()
	switch t.Kind {
	case "host":
		if d.screen == screenTerms {
			d.lastTermTab = t.ID
			d.termFocus = "host"
			d.current = t.HostID
			d.currentSession = tabSession(t)
			if ts := d.terms[tabSession(t)]; ts != nil {
				ts.wantFocus = true
			}
			return
		}
		d.currentSession = tabSession(t)
		d.openHost(t.HostID)
	case "local":
		d.focusLocalSession(t.HostID)
	case "batch":
		d.screen = screenBatch
		d.ensureBatchTab()
	case "settings":
		d.openSettings()
	}
}

// focusTabTerminal turns a tab click into a focus request for the terminal
// itself. Setting wantFocus covers the next build; Handle.Focus makes the
// request survive event processing even if the tab's canvas was just created.
func (d *desk) focusTabTerminal(tab workTab) {
	switch tab.Kind {
	case "host":
		if ts := d.terms[tabSession(tab)]; ts != nil {
			ts.wantFocus = true
			ts.handle.Focus()
		}
	case "local":
		if ls := d.locals[tab.HostID]; ls != nil && ls.Term != nil {
			ls.Term.wantFocus = true
			ls.Term.handle.Focus()
		}
	}
}

func (d *desk) tabIndex(id string) int {
	for i := range d.tabs {
		if d.tabs[i].ID == id {
			return i
		}
	}
	return -1
}

func (d *desk) tabHasLiveTerminal(t workTab) bool {
	switch t.Kind {
	case "host":
		// Session state only. A shared host-level connection must never make
		// another tab look connected or make its close prompt fire.
		ts := d.terms[tabSession(t)]
		return ts != nil && (ts.connecting.Load() || ts.shellWriter() != nil)
	case "local":
		return d.localSessionCommandRunning(d.locals[t.HostID])
	case "batch":
		return d.batchRunning
	}
	return false
}

func (d *desk) disconnectedHostTabs() []workTab {
	var out []workTab
	for _, t := range d.tabs {
		if t.Kind == "host" && !d.tabHasLiveTerminal(t) {
			out = append(out, t)
		}
	}
	return out
}

func (d *desk) requestCloseTabs(tabs []workTab) {
	tabs = d.existingTabs(tabs)
	if len(tabs) == 0 {
		return
	}
	var live, quiet []workTab
	for _, t := range tabs {
		if d.tabHasLiveTerminal(t) {
			live = append(live, t)
		} else {
			quiet = append(quiet, t)
		}
	}
	// Disconnected tabs never need a prompt: close them before asking about
	// the live sessions, so cancelling a mixed batch leaves only the tabs that
	// were actually still connected.
	if len(quiet) > 0 {
		d.closeTabsNow(quiet)
	}
	if len(live) == 0 || d.settings.SkipCloseConfirm {
		if len(live) > 0 {
			d.closeTabsNow(live)
		}
		return
	}
	title := L("关闭终端")
	message := ""
	if len(live) == 1 {
		if live[0].Kind == "host" {
			if d.status[live[0].HostID] == "connecting" {
				title = L("取消连接")
				message = L("主机仍在连接中。关闭标签会立即取消本次连接，不会等待网络响应。")
			} else if h, ok := d.host(live[0].HostID); ok && hostproto.IsAgent(h.Protocol) {
				title = L("关闭 Agent 终端")
				message = L("要关闭这个 Agent 终端标签页吗？终端中未保存的工作可能会丢失。")
			} else {
				title = L("关闭 SSH 会话")
				message = L("要关闭这个 SSH 终端标签页吗？远程会话中未保存的工作可能会丢失。")
			}
		} else if live[0].Kind == "local" {
			title = L("关闭本地终端")
			message = L("要关闭这个本地终端标签页吗？正在运行的命令会被终止。")
		} else {
			message = L("要关闭这个终端标签页吗？正在运行的任务会被终止，未保存的工作可能会丢失。")
		}
	} else {
		title = fmt.Sprintf(L("关闭 %d 个终端"), len(live))
		message = fmt.Sprintf(L("要关闭这 %d 个终端吗？正在运行的任务会被终止，未保存的工作可能会丢失。"), len(live))
	}
	d.confirm = confirmState{
		Open:          true,
		Danger:        true,
		Title:         title,
		Message:       message,
		ConfirmLabel:  L("关闭终端"),
		CheckboxLabel: L("下次不再询问"),
		CheckboxFunc: func(checked bool) {
			if checked {
				d.setSkipCloseConfirm(true)
			}
		},
		Action: func() { d.closeTabsNow(live) },
	}
}

func (d *desk) existingTabs(in []workTab) []workTab {
	seen := map[string]bool{}
	for _, t := range in {
		if t.ID != "" {
			seen[t.ID] = true
		}
	}
	var out []workTab
	for _, t := range d.tabs {
		if seen[t.ID] {
			out = append(out, t)
			delete(seen, t.ID)
		}
	}
	return out
}

func (d *desk) setSkipCloseConfirm(skip bool) {
	d.settings.SkipCloseConfirm = skip
	st := d.app.Store.Settings()
	st.SkipCloseConfirm = skip
	if err := d.app.Store.SetSettings(st); err != nil {
		d.toastErr(L("保存终端关闭设置失败：") + err.Error())
	}
}

func (d *desk) closeTabsNow(tabs []workTab) {
	tabs = d.existingTabs(tabs)
	if len(tabs) == 0 {
		return
	}
	activeID := d.activeTabID()
	original := append([]workTab(nil), d.tabs...)
	activeIndex := d.tabIndex(activeID)
	activeClosed := false
	closedHosts := map[string]bool{}
	for _, t := range tabs {
		if t.ID == activeID {
			activeClosed = true
		}
		if t.Kind == "host" {
			closedHosts[t.HostID] = true
		}
		d.cleanupTab(t)
		d.forgetTabChrome(t.ID)
	}
	ids := map[string]bool{}
	for _, t := range tabs {
		ids[t.ID] = true
	}
	kept := d.tabs[:0]
	for _, t := range d.tabs {
		if !ids[t.ID] {
			kept = append(kept, t)
		}
	}
	d.tabs = kept
	d.pruneClosedHostTabs(closedHosts)
	if !activeClosed {
		return
	}
	if len(d.tabs) == 0 {
		d.goOverview()
		return
	}

	// Closing the active tab returns to the tab immediately to its left. If
	// there is none (the first tab was active), fall back to the first tab
	// that remains. Only an empty tab strip returns to the overview.
	nextIndex := -1
	for i := activeIndex - 1; i >= 0 && i < len(original); i-- {
		if !ids[original[i].ID] {
			nextIndex = d.tabIndex(original[i].ID)
			break
		}
	}
	if nextIndex < 0 {
		for i := activeIndex + 1; i < len(original); i++ {
			if !ids[original[i].ID] {
				nextIndex = d.tabIndex(original[i].ID)
				break
			}
		}
	}
	if nextIndex < 0 {
		nextIndex = 0
	}
	d.activateTab(d.tabs[nextIndex])
	if d.screen == screenTerms && len(d.terminalTabs()) == 1 {
		if t := d.terminalTabs(); len(t) == 1 && t[0].Kind == "local" {
			d.screen = screenLocal
			d.currentLocal = t[0].HostID
		} else {
			d.screen = screenHost
		}
	}
}

// closeHostSessionTab closes this tab's shell and its own session connection.
// Other tabs for the same host keep their separate connections and panels.
func (d *desk) closeHostSessionTab(t workTab) {
	session := tabSession(t)
	connKey := sessionConnKey(t.HostID, session)
	if ts := d.terms[session]; ts != nil {
		if sh, ok := ts.shellWriter().(interface{ Close() }); ok {
			sh.Close()
		}
		if ts.connKey != "" {
			connKey = ts.connKey
		}
		ts.invalidateAttempt()
		ts.connecting.Store(false)
		ts.clearShell()
		delete(d.terms, session)
	}
	d.app.Hub.ForceDisconnectKey(connKey)
	d.dropFilePanel(session)
	if d.currentSession == session {
		d.currentSession = ""
	}
}

func (d *desk) pruneClosedHostTabs(closed map[string]bool) {
	for hostID := range closed {
		if d.anyHostTab(hostID) {
			continue
		}
		d.forceDisconnectHost(hostID)
		d.dropFilePanelsForHost(hostID)
	}
}

func (d *desk) reconnectTab(tab workTab) {
	h, ok := d.host(tab.HostID)
	if !ok {
		return
	}
	if hostproto.IsFTP(h.Protocol) {
		d.loadFiles(tab.HostID, d.filesDir)
		return
	}
	session := tabSession(tab)
	d.current = tab.HostID
	d.currentSession = session
	if ts := d.terms[session]; ts != nil {
		if sh, ok := ts.shellWriter().(interface{ Close() }); ok {
			sh.Close()
		}
		if ts.connKey != "" {
			d.app.Hub.ForceDisconnectKey(ts.connKey)
		}
		ts.invalidateAttempt()
		ts.connecting.Store(false)
		ts.clearShell()
		ts.err = ""
	}
	d.openTerminalInSession(tab.HostID, session)
}

func (d *desk) cleanupTab(t workTab) {
	d.forgetSidePanel(t.ID)
	if d.detachedTabs[t.ID] != nil {
		d.closeDetachedForTab(t.ID)
	}
	switch t.Kind {
	case "host":
		d.closeHostSessionTab(t)
	case "local":
		d.closeLocalSession(t.ID)
		if d.currentLocal == t.ID {
			d.currentLocal = ""
		}
	case "batch":
		if d.batchRunning {
			d.stopBatch()
		}
	}
}

// dragTabToPointer moves the dragged tab to the insertion slot under the
// pointer. Detached tabs are not part of the main strip, so reordering leaves
// them where they are instead of dragging their hidden slot along.
func (d *desk) dragTabToPointer(id string, x float32) {
	tabs := d.mainTabs()
	from := -1
	for i := range tabs {
		if tabs[i].ID == id {
			from = i
			break
		}
	}
	if from < 0 || len(tabs) < 2 {
		return
	}
	to := 0
	for _, tab := range tabs {
		if tab.ID == id {
			continue
		}
		b := d.tabChipRect(tab.ID)
		if b.W <= 0 {
			continue
		}
		if x > b.X+b.W/2 {
			to++
		}
	}
	if to >= len(tabs) {
		to = len(tabs) - 1
	}
	if to == from {
		return
	}
	t := tabs[from]
	if to < from {
		copy(tabs[to+1:from+1], tabs[to:from])
	} else {
		copy(tabs[from:to], tabs[from+1:to+1])
	}
	tabs[to] = t
	// Put the detached windows after the main strip in d.tabs. Their position
	// is irrelevant to the strip, but keeping the relative order stable means
	// closing and reattaching does not shuffle the remaining tabs.
	detached := make([]workTab, 0, len(d.tabs)-len(tabs))
	for _, tab := range d.tabs {
		if tab.Detached {
			detached = append(detached, tab)
		}
	}
	d.tabs = append(tabs, detached...)
}

func (d *desk) tabBar() {
	tabs := d.mainTabs()
	ui.Row().Style(s.Padding(5, 14), s.Gap(4), s.Align(s.Center), s.Background(s.Palette.Background), s.BorderColor(s.Palette.
		Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(tabs) > 0 {
			ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Grow(1)).Children(func() {
				ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					mergeAt := d.detachedMergeInsertIndex(tabs)
					for i, tab := range tabs {
						if i == mergeAt {
							d.tabMergePreview(d.detachedMergeTab)
						}
						d.tabChip(tab)
					}
					if mergeAt == len(tabs) {
						d.tabMergePreview(d.detachedMergeTab)
					}
				})
			})
		} else {
			ui.Row().Style(s.Grow(1))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(d.terminalTabs()) > 1 {
			split := ui.Button("").Label(ternary(d.screen == screenTerms, L("退出分屏"), L("分屏"))).
				Tooltip(L("平铺显示所有终端")).Style(s.Width(26), s.Height(26), s.Padding(0), s.Align(s.Center), s.Justify(s.Center))
			split.Children(func() {
				// TODO(mygo 1.0): .TextColor(ternary(d.screen == screenTerms, s.Palette.Accent, s.Palette.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(iconLayers).Style(s.Width(14), s.Height(14), s.TextColor(ternary(d.screen == screenTerms, s.Palette.Accent, s.Palette.TextMuted)))
			})
			split.OnClick(func() {
				d.toggleTerminalTilesView()
			})
		}
		add := ui.Button("").Label(L("新建本地终端")).Tooltip(L("新建一个本地终端")).
			Style(s.Width(26), s.Height(26), s.Padding(0), s.Align(s.Center), s.Justify(s.Center))
		add.Children(func() {
			ui.Icon(iconPlus).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Accent))
		})
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if add.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			add.Background(s.Palette.SurfaceHover)
		}
		add.OnClick(func() {
			d.openLocalTerminal()
		})
	})
	if d.tabDrag.active {
		d.tabDragGhost()
	}
}

func (d *desk) tabContextMenu(m *ui.Menu, anchorID string) {
	idx := d.tabIndex(anchorID)
	if idx < 0 {
		return
	}
	tab := d.tabs[idx]
	reconnectable := tab.Kind == "host"
	if reconnectable {
		if h, ok := d.host(tab.HostID); ok && hostproto.IsFTP(h.Protocol) {
			reconnectable = false
		}
	}
	left := append([]workTab(nil), d.tabs[:idx]...)
	right := append([]workTab(nil), d.tabs[idx+1:]...)
	all := append([]workTab(nil), d.tabs...)
	disconnected := d.disconnectedHostTabs()

	if reconnectable {
		m.Item(L("重连")).OnClick(func() {
			d.reconnectTab(tab)
		})
		m.Separator()
	}
	if (tab.Kind == "host" || tab.Kind == "local") && !tab.Detached {
		m.Item(L("在新窗口打开")).OnClick(func() {
			d.detachTabAt(tab.ID, -1, -1)
		})
		m.Separator()
	}
	m.Item(L("关闭当前标签")).OnClick(func() {
		d.requestCloseTabs([]workTab{d.tabs[idx]})
	})
	m.Item(L("关闭左边标签")).Disabled(len(left) == 0).OnClick(func() {
		d.requestCloseTabs(left)
	})
	m.Item(L("关闭右边标签")).Disabled(len(right) == 0).OnClick(func() {
		d.requestCloseTabs(right)
	})
	m.Separator()
	m.Item(L("关闭全部标签")).OnClick(func() {
		d.requestCloseTabs(all)
	})
	m.Item(L("断开连接的标签")).Disabled(len(disconnected) == 0).OnClick(func() {
		d.requestCloseTabs(disconnected)
	})
	m.Separator()
	m.Item(L("强制关闭所有标签")).OnClick(func() {
		d.closeTabsNow(all)
	})
}

func (d *desk) sessionDotStatus(tab workTab) (string, string) {
	if tab.Kind != "host" {
		return hostTabDotStatus("")
	}
	ts := d.terms[tabSession(tab)]
	if ts == nil {
		return hostTabDotStatus("")
	}
	switch {
	case ts.shellWriter() != nil:
		return hostTabDotStatus("connected")
	case ts.connecting.Load():
		return hostTabDotStatus("connecting")
	case ts.err != "":
		return hostTabDotStatus("error")
	default:
		return hostTabDotStatus("")
	}
}

func hostTabDotStatus(st string) (string, string) {
	switch st {
	case "connected", "online":
		return "connected", ternary(st == "online", L("Agent 在线"), L("已连接"))
	case "connecting":
		return "error", L("连接中")
	case "waiting":
		return "error", L("等待 Agent 上报")
	case "offline":
		return "error", L("Agent 离线")
	default:
		return "error", L("未连接，双击标签连接")
	}
}

func (d *desk) tabByID(id string) (workTab, bool) {
	if i := d.tabIndex(id); i >= 0 {
		return d.tabs[i], true
	}
	return workTab{}, false
}

func (d *desk) tabDragGhost() {
	c := ui.Current()
	if !d.tabDrag.active {
		return
	}
	tab, ok := d.tabByID(d.tabDrag.id)
	if !ok {
		return
	}
	b := d.tabDrag.rect
	if b.W <= 0 || b.H <= 0 {
		return
	}
	t := c.Theme()
	left := d.tabDrag.pointerX - d.tabDrag.grabX
	top := d.tabDrag.pointerY - d.tabDrag.grabY - 2
	pose := s.Transform{Scale: 1.025}
	if d.tabDrag.outside {
		// Lifting the ghost as it leaves the window makes the tear-off
		// read as one motion instead of a tab that suddenly disappears.
		pose = s.Transform{Y: -2, Scale: 1.045}
	}
	ui.Overlay(func() {
		// TODO(mygo 1.0): .Left(left) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Width(b.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(b.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.26)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(s.Palette.Accent.Alpha(0.60)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		ghost := ui.Row().Key("tab-drag-ghost").Style(s.Position(s.Absolute), s.Left(left), s.Top(top), s.Width(b.W), s.Height(b.H), s.Padding(3, 9), s.Gap(5), s.Align(s.Center), s.Radius(9), s.Background(s.Palette.
			Accent.Alpha(0.26)), s.BorderWidth(1), s.BorderColor(s.Palette.
			Accent.Alpha(0.60)), s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 22, Spread: 0, Color: s.RGBA(20, 17, 26, 0.18)})).
			AnimatePose(pose, ui.Snappy).IgnoreInput(true)
		ghost.Children(func() {
			d.tabChipBody(tab, s.Palette.Accent, t, false)
		})
	})
}

// tabChipBody paints the icon, title and close affordance shared by the tab
// strip and the floating preview that follows the pointer while dragging.
func (d *desk) tabChipBody(tab workTab, fg s.Color, t *ui.Theme, interactive bool) {
	switch tab.Kind {
	case "host":
		dotStatus, tip := d.sessionDotStatus(tab)
		statusDot(dotStatus, 7).Tooltip(tip)
	case "local":
		// TODO(mygo 1.0): .TextColor(t.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconTerminal).Style(s.Width(13), s.Height(13), s.TextColor(t.Accent))
	case "batch":
		// TODO(mygo 1.0): .TextColor(t.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconLayers).Style(s.Width(13), s.Height(13), s.TextColor(t.Accent))
	case "settings":
		// TODO(mygo 1.0): .TextColor(t.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconSettings).Style(s.Width(13), s.Height(13), s.TextColor(t.Accent))
	}
	ui.Text(d.tabDisplayTitle(tab)).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(fg), s.SingleLine(true))
	if !interactive {
		ui.Row().Style(s.Width(20), s.Height(20), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconX).Style(s.Width(10), s.Height(10), s.TextColor(t.TextMuted))
		})
		return
	}
	closeLabel := L("关闭标签")
	closeTip := L("关闭标签")
	if d.tabHasLiveTerminal(tab) {
		closeTip = L("关闭终端 · 断开当前会话")
	}
	// TODO(mygo 1.0): .Background(t.Accent.Alpha(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	close := ui.Button("").Label(closeLabel).Tooltip(closeTip).
		Style(s.Width(20), s.Height(20), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.Background(t.Accent.Alpha(0)), s.BorderWidth(0), s.BorderColor(t.Border))
	close.Children(func() {
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconX).Style(s.Width(10), s.Height(10), s.TextColor(t.TextMuted))
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if close.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		close.Background(t.SurfaceHover)
	}
	close.OnClick(func() {
		d.requestCloseTabs([]workTab{tab})
	})
}

// detachedMergeInsertIndex places the merge placeholder where the detached
// tab will land, so dragging a window over the strip previews the result
// instead of silently swallowing the tab at the end.
func (d *desk) detachedMergeInsertIndex(tabs []workTab) int {
	if d.detachedMergeTab == "" {
		return -1
	}
	i := d.tabIndex(d.detachedMergeTab)
	if i < 0 {
		return -1
	}
	n := 0
	for j := 0; j < i; j++ {
		if !d.tabs[j].Detached {
			n++
		}
	}
	if n > len(tabs) {
		return len(tabs)
	}
	return n
}

func (d *desk) tabMergePreview(tabID string) {
	i := d.tabIndex(tabID)
	if i < 0 {
		return
	}
	tab := d.tabs[i]

	// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.06)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(s.Palette.Accent.Alpha(0.30)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Height(29), s.Padding(3, 9), s.Gap(5), s.Align(s.Center), s.Radius(9), s.Background(s.Palette.
		Accent.Alpha(0.06)), s.BorderWidth(1), s.BorderColor(s.Palette.
		Accent.Alpha(0.30))).
		IgnoreInput(true).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if tab.Kind == "host" {
			dotStatus, _ := d.sessionDotStatus(tab)
			statusDot(dotStatus, 7)
		} else {
			// TODO(mygo 1.0): .TextColor(s.Palette.Accent.Alpha(0.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconTerminal).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.Accent.Alpha(0.65)))
		}
		// TODO(mygo 1.0): .TextColor(s.Palette.Accent.Alpha(0.72)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(d.tabDisplayTitle(tab)).Style(s.FontSize(12), s.TextColor(s.Palette.Accent.Alpha(0.72)), s.SingleLine(true))
		// TODO(mygo 1.0): .TextColor(s.Palette.Accent.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconChevronDown).Style(s.Width(10), s.Height(10), s.TextColor(s.Palette.Accent.Alpha(0.55)))
	})
}

func (d *desk) tabChip(tab workTab) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	viewW, viewH := c.Size()
	active := d.activeTabID() == tab.ID
	bg := s.Transparent
	edge := s.Transparent
	fg := s.Palette.TextMuted
	if active {
		bg = s.Palette.Accent.Alpha(0.20)
		edge = s.Palette.Accent.Alpha(0.34)
		fg = s.Palette.Accent
	}
	dragging := d.tabDrag.id == tab.ID && d.tabDrag.active
	cursor := s.CursorGrab
	if dragging {
		bg = s.Palette.Accent.Alpha(0.26)
		edge = s.Palette.Accent.Alpha(0.60)
		fg = s.Palette.Accent
		cursor = s.CursorGrabbing
	}
	if d.tabRects == nil {
		d.tabRects = map[string]ui.Rect{}
	}
	row := ui.Row().Key(tab.ID).Style(s.Padding(3, 9), s.Gap(5), s.Align(s.Center), s.Radius(9), s.Cursor(cursor))
	if dragging {
		// The strip keeps a blank slot of the chip's size while the floating
		// preview follows the pointer. The slot jumps between positions with
		// no glide, so the preview never lags behind the finger.
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		row.Width(d.tabDrag.rect.W).Height(d.tabDrag.rect.H).
			Background(s.Transparent).Border(0, s.Transparent).
			Transition(ui.ElementTransition{Duration: -1})
	} else {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(bg).Border(1, edge).Transition(tabTransition).
			Tooltip(L("拖动调整标签顺序，拖出窗口可分离为独立窗口"))
		row.Children(func() {
			d.tabChipBody(tab, fg, t, true)
		})
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if row.Hovered() && !active && !dragging && !d.tabDrag.active {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(s.Palette.SurfaceHover)
	}
	row.OnClick(func() {
		d.activateTab(tab)
		d.focusTabTerminal(tab)
	})
	// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
	if row.DoubleClicked() && tab.Kind == "host" {
		d.openHost(tab.HostID)
		d.openTerminal(tab.HostID)
	}
	row.Draw(func(p *ui.Painter, r ui.Rect) {
		d.tabRects[tab.ID] = r
	})
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	row.HandleInput(func(ev ui.InputEvent) bool {
		origin := d.tabChipRect(tab.ID).X
		// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button != 0 {
				return false
			}
			b := d.tabChipRect(tab.ID)
			d.tabDrag = tabDragState{
				id: tab.ID, startX: b.X + ev.X, startY: b.Y + ev.Y,
				grabX: ev.X, grabY: ev.Y, pointerX: b.X + ev.X, pointerY: b.Y + ev.Y,
				rect: b,
			}
			return false
		case ui.InputPointerMove:
			if d.tabDrag.id != tab.ID || ev.Button != 0 {
				return false
			}
			x := origin + ev.X
			y := d.tabDrag.rect.Y + ev.Y
			d.tabDrag.pointerX = x
			d.tabDrag.pointerY = y
			if x-d.tabDrag.startX > -6 && x-d.tabDrag.startX < 6 && y-d.tabDrag.startY > -6 && y-d.tabDrag.startY < 6 {
				return false
			}
			d.tabDrag.active = true
			// Captured pointer events keep coming after the cursor leaves the
			// window. Releasing there detaches the terminal into its own
			// native window instead of reordering a tab the user cannot see.
			d.tabDrag.outside = x < 0 || x > viewW || y < 0 || y > viewH
			if !d.tabDrag.outside {
				d.dragTabToPointer(tab.ID, x)
			}
			return true
		case ui.InputPointerUp:
			if d.tabDrag.id != tab.ID {
				return false
			}
			active := d.tabDrag.active
			outside := d.tabDrag.outside
			px, py := d.tabDrag.pointerX, d.tabDrag.pointerY
			d.tabDrag = tabDragState{}
			if !active || ev.Canceled {
				return active
			}
			if outside {
				// Paint the real chip once before removing it, so the tab's
				// Exit transition starts from the tab the user was dragging,
				// not from the invisible slot used while the ghost follows
				// the pointer.
				d.invalidate()
				time.AfterFunc(16*time.Millisecond, func() {
					mygo.RunOnMain(func() {
						d.detachTabAt(tab.ID, px, py)
					})
				})
				return true
			}
			d.dragTabToPointer(tab.ID, origin+ev.X)
			return true
		}
		return false
	})
	row.PopoverMenu(func(m *ui.Menu) { d.tabContextMenu(m, tab.ID) })
}

func (d *desk) hostGroups() []string {
	seen := map[string]bool{}
	var out []string
	for _, g := range d.app.Store.Groups() {
		g = strings.TrimSpace(g)
		if g == "" || g == "未分组" || seen[g] {
			continue
		}
		seen[g] = true
		out = append(out, g)
	}
	for _, h := range d.hosts {
		g := strings.TrimSpace(h.Group)
		if g == "" || g == "未分组" || seen[g] {
			continue
		}
		seen[g] = true
		out = append(out, g)
	}
	sort.Strings(out)
	return out
}

func (d *desk) hostsInGroup(group string) []HostSummary {
	var out []HostSummary
	for _, h := range d.hosts {
		if h.Group == group {
			out = append(out, h)
		}
	}
	return out
}

func (d *desk) selectGroup(group string) int {
	d.selection.Clear()
	for _, h := range d.hostsInGroup(group) {
		d.selection.Add(h.ID)
	}
	d.multiSelecting = d.selection.Len() > 0
	return d.selection.Len()
}
