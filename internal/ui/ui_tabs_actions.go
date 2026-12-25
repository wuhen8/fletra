package ui

import (
	"fmt"

	"github.com/wuhen8/fletra/internal/hostproto"
)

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
	if len(quiet) > 0 {
		// Closing quiet tabs also changes the tab strip behind the prompt.
		d.invalidate()
		d.scheduleView()
	}
	d.invalidateModals()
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
		d.goHome()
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
	}
	d.dropTermState(session)
	d.app.Hub.ForceDisconnectKey(connKey)
	d.sftpSessionClosed(t.HostID, session, connKey)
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
		d.dropSFTPView(hostID)
	}
}

func (d *desk) reconnectTab(tab workTab) {
	h, ok := d.host(tab.HostID)
	if !ok {
		return
	}
	if hostproto.IsFTP(h.Protocol) {
		d.loadFiles(tab.HostID, d.prepareSFTPView(tab.HostID).filesDir)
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
		if ls := d.locals[t.ID]; ls != nil {
			if ls.Term != nil {
				ls.Term.close()
			}
			delete(d.locals, t.ID)
		}
		if d.currentLocal == t.ID {
			d.currentLocal = ""
		}
	case "batch":
		if d.batchRunning {
			d.stopBatch()
		}
	}
}
