package ui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
)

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
		if len(tabs) > 0 {
			d.scrollPane("ui_tabs.go:1").Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Grow(1)).Children(func() {
				ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					mergeAt := d.detachedMergeInsertIndex(tabs)
					ui.For(tabs, func(t workTab) string { return t.ID }, func(t workTab) {
						d.tabChip(t)
					})
					if mergeAt >= 0 {
						d.tabMergePreview(d.detachedMergeTab)
					}
				})
			})
		} else {
			ui.Row().Style(s.Grow(1))
		}
		if len(d.terminalTabs()) > 1 {
			split := ui.Button("").Label(ternary(d.screen == screenTerms, L("退出分屏"), L("分屏"))).
				Tooltip(L("平铺显示所有终端")).Style(s.Width(26), s.Height(26), s.Padding(0), s.Align(s.Center), s.Justify(s.Center))
			split.Children(func() {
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
		add.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
		add.OnClick(func() {
			d.openLocalTerminal()
		})
	})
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

func (d *desk) notifyTabDrag() {
	if d.tabDragVer != nil {
		d.tabDragVer.Set(d.tabDragVer.Get() + 1)
	}
}

func (d *desk) tabDragOverlay() {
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
	ghost := ui.Row().Key("tab-drag-ghost").Style(s.Position(s.Absolute), s.Left(left), s.Top(top), s.Width(b.W), s.Height(b.H), s.Padding(3, 9), s.Gap(5), s.Align(s.Center), s.Radius(9), s.Background(s.Palette.
		Accent.Alpha(0.26)), s.BorderWidth(1), s.BorderColor(s.Palette.
		Accent.Alpha(0.60)), s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 22, Spread: 0, Color: s.RGBA(20, 17, 26, 0.18)}),
		s.Pose(pose), ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true})).IgnoreInput(true)
	ghost.Children(func() {
		d.tabChipBody(tab, s.Palette.Accent, t, false)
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
		ui.Icon(iconTerminal).Style(s.Width(13), s.Height(13), s.TextColor(t.Accent))
	case "batch":
		ui.Icon(iconLayers).Style(s.Width(13), s.Height(13), s.TextColor(t.Accent))
	case "settings":
		ui.Icon(iconSettings).Style(s.Width(13), s.Height(13), s.TextColor(t.Accent))
	}
	ui.Text(d.tabDisplayTitle(tab)).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(fg), s.SingleLine(true))
	if !interactive {
		ui.Row().Style(s.Width(20), s.Height(20), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(iconX).Style(s.Width(10), s.Height(10), s.TextColor(t.TextMuted))
		})
		return
	}
	closeLabel := L("关闭标签")
	closeTip := L("关闭标签")
	if d.tabHasLiveTerminal(tab) {
		closeTip = L("关闭终端 · 断开当前会话")
	}
	close := ui.Button("").Label(closeLabel).Tooltip(closeTip).
		Style(s.Width(20), s.Height(20), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.Background(t.Accent.Alpha(0)), s.BorderWidth(0), s.BorderColor(t.Border))
	close.Children(func() {
		ui.Icon(iconX).Style(s.Width(10), s.Height(10), s.TextColor(t.TextMuted))
	})
	close.Style(s.Hover(s.Background(t.SurfaceHover)))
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

	ui.Row().Style(s.Height(29), s.Padding(3, 9), s.Gap(5), s.Align(s.Center), s.Radius(9), s.Background(s.Palette.
		Accent.Alpha(0.06)), s.BorderWidth(1), s.BorderColor(s.Palette.
		Accent.Alpha(0.30))).
		IgnoreInput(true).Children(func() {
		if tab.Kind == "host" {
			dotStatus, _ := d.sessionDotStatus(tab)
			statusDot(dotStatus, 7)
		} else {
			ui.Icon(iconTerminal).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.Accent.Alpha(0.65)))
		}
		ui.Text(d.tabDisplayTitle(tab)).Style(s.FontSize(12), s.TextColor(s.Palette.Accent.Alpha(0.72)), s.SingleLine(true))
		ui.Icon(iconChevronDown).Style(s.Width(10), s.Height(10), s.TextColor(s.Palette.Accent.Alpha(0.55)))
	})
}

func (d *desk) tabChip(tab workTab) {
	c := ui.Current()
	t := c.Theme()
	view := c.Size().Get()
	viewW, viewH := view.Width, view.Height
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
	rowAttrs := []s.Attr{s.Padding(3, 9), s.Gap(5), s.Align(s.Center), s.Radius(9), s.Cursor(cursor)}
	if dragging {
		// The strip keeps a blank slot of the chip's size while the floating
		// preview follows the pointer. The slot jumps between positions with
		// no glide, so the preview never lags behind the finger.
		rowAttrs = append(rowAttrs, s.Width(d.tabDrag.rect.W), s.Height(d.tabDrag.rect.H), s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent))
	} else {
		rowAttrs = append(rowAttrs, s.Background(bg), s.BorderWidth(1), s.BorderColor(edge), ui.Animate(&ui.Transition{Animation: tabSpring, Position: true, Colors: true, Shadow: true, ExitDuration: 150 * time.Millisecond}), s.Enter(tabEnter()), s.Exit(tabExit()))
	}
	row := ui.Row().Key(tab.ID).Style(rowAttrs...)
	row.Tooltip(L("拖动调整标签顺序，拖出窗口可分离为独立窗口"))
	if !dragging {
		row.Children(func() {
			d.tabChipBody(tab, fg, t, true)
		})
	}
	if !active && !dragging && !d.tabDrag.active {
		row.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
	}
	row.OnClick(func() {
		d.activateTab(tab)
		d.focusTabTerminal(tab)
	})
	row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Clicks >= 2 && tab.Kind == "host" {
			d.openHost(tab.HostID)
			d.openTerminal(tab.HostID)
		}
	})
	row.Draw(func(p *ui.Painter, r ui.Rect) {
		d.tabRects[tab.ID] = r
	})
	row.OnPointer(func(ev ui.PointerEvent) {
		d.tabChipPointer(tab, ev, viewW, viewH)
	})
	row.ContextMenu(func(m *ui.Menu) { d.tabContextMenu(m, tab.ID) })
}
