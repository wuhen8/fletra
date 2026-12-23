package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
)

func (d *desk) hostView() {
	h, ok := d.host(d.current)
	if !ok {
		d.screen = screenOverview
		d.overviewView()
		return
	}
	if hostproto.IsFTP(h.Protocol) {
		d.ftpHostView(h)
		return
	}
	ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		if d.sidePanel != "" && hostproto.IsSSH(h.Protocol) {
			d.dockedTerminalWorkspace(h, func() {
				ui.Column().Style(s.Height(s.Fill), s.Padding(0, 10, 10, 10)).Children(func() {
					d.terminalTab(h)
				})
			})
		} else {
			ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Padding(0, 10, 10, 10)).Children(func() {
				d.terminalTab(h)
			})
			d.hostRail(h)
		}
	})
}

// dockedTerminalWorkspace is the right-hand dock shared by host and local
// terminals. The terminal is the first Split pane and the SFTP/stats drawer is
// the second; the divider is a real, draggable boundary. This is deliberately
// not an overlay: the drawer takes its own column, the terminal keeps its left
// origin and gives up columns on the right, exactly like Motty's file dock.
func (d *desk) dockedTerminalWorkspace(h HostSummary, terminal func()) {
	if d.sidePanelWidth < minRightPanelWidth {
		d.sidePanelWidth = defaultRightPanelW
	}
	if d.sidePanelWidth > maxRightPanelWidth {
		d.sidePanelWidth = maxRightPanelWidth
	}
	ui.Split(bindF32(&d.sidePanelWidth), terminal, func() {
		if d.win == nil {
			// A headless build has no frame loop: a dynamic pane there
			// outlives the test window. Tests rebuild the page on every
			// change instead, as they always did.
			d.sidePanelView(h)
			return
		}
		ui.DynamicOn(d.sidePanelVer.Get, func(int) {
			d.buildRegion(func() {
				d.sidePanelView(h)
			})
		})
	}).Second().Gap(0).Reset(defaultRightPanelW).
		Limits(ui.SplitLimits{
			FirstMin:  terminalMinWidth,
			SecondMin: minRightPanelWidth,
			SecondMax: maxRightPanelWidth,
		}).Style(s.Grow(1), s.Height(s.Fill))
	d.hostRail(h)
}

// dropTermState stops a terminal's workers and forgets it. Callers use it
// instead of deleting the map entry so the resize and reply goroutines end
// with the tab.
func (d *desk) dropTermState(session string) {
	if ts := d.terms[session]; ts != nil {
		ts.close()
		delete(d.terms, session)
	}
}

func (d *desk) termForSession(session string) *termState {
	if ts := d.terms[session]; ts != nil {
		return ts
	}
	ts := newTermState(normalizeTerminalScrollback(d.settings.TerminalScrollback))
	d.terms[session] = ts
	d.bindTerm(ts)
	return ts
}

// termFor accepts either a host id or a session key. A host resolves to the
// session the user is looking at, so command sending follows the active tab
// when one host has several terminal tabs.
func (d *desk) termFor(id string) *termState {
	if ts := d.terms[id]; ts != nil {
		return ts
	}
	if _, ok := d.host(id); ok {
		session := d.sessionForHost(id)
		if session != id {
			return d.termForSession(session)
		}
	}
	return d.termForSession(id)
}

func (d *desk) sessionHost(session string) string {
	if _, ok := d.host(session); ok {
		return session
	}
	for i := range d.tabs {
		if d.tabs[i].Kind == "host" && tabSession(d.tabs[i]) == session {
			return d.tabs[i].HostID
		}
	}
	return ""
}

func (d *desk) hostConnected(hostID string) bool {
	if d.status[hostID] == "connected" {
		return true
	}
	for session, ts := range d.terms {
		if d.sessionHost(session) == hostID && ts != nil && ts.shellWriter() != nil {
			return true
		}
	}
	return false
}

func (d *desk) hostHasLiveTerm(hostID string) bool {
	for session, ts := range d.terms {
		if d.sessionHost(session) != hostID || ts == nil {
			continue
		}
		if ts.connecting.Load() || ts.shellWriter() != nil {
			return true
		}
	}
	return false
}

func (d *desk) currentHostTerm() *termState {
	session := d.sessionForHost(d.current)
	d.currentSession = session
	return d.termForSession(session)
}

var (
	terminalSurface  = s.RGB(12, 10, 16)
	terminalInk      = s.Hex("#F2EEF5")
	terminalMuted    = s.Hex("#A69FAD")
	terminalAccent   = s.Hex("#D3BDEB")
	terminalError    = s.Hex("#FF9A90")
	searchBg         = s.RGBA(255, 209, 102, 0.28)
	searchSelectedBg = s.RGBA(255, 209, 102, 0.55)
	searchSelectedFg = s.Hex("#1C1620")
)
