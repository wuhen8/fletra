package ui

import (
	"fmt"
	"time"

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
	closeArm bool
}

// tabSpring gives reordered chips a short, slightly soft glide instead of
// snapping between slots. Colors and shadows share it so the dragged chip
// lifts and settles with the same motion.
var tabSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.06}}

// tabEnter and tabExit drop a chip in and lift it away: the strip animates
// the chip entering, and one torn into a native window leaves in place.
func tabEnter() s.Attr { return s.Of(s.Y(5), s.Scale(0.97), s.Opacity(0)) }
func tabExit() s.Attr  { return s.Of(s.Y(-4), s.Scale(0.97), s.Opacity(0)) }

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
