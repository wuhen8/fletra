package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
)

const (
	sidePanelFiles = "files"
	sidePanelStats = "stats"
)

// switchSidePanelTo gives every terminal tab its own drawer state. A tab that
// has SFTP or host stats open must not make the same drawer appear on the next
// tab; switching back restores exactly what that tab had before.
func (d *desk) switchSidePanelTo(tabID string) {
	if d.sidePanelByTab == nil {
		d.sidePanelByTab = map[string]string{}
	}
	if d.sidePanelTab != "" {
		d.sidePanelByTab[d.sidePanelTab] = d.sidePanel
	}
	d.sidePanelTab = tabID
	if tabID == "" {
		d.sidePanel = ""
		return
	}
	d.sidePanel = d.sidePanelByTab[tabID]
}

func (d *desk) forgetSidePanel(tabID string) {
	if tabID == "" {
		return
	}
	delete(d.sidePanelByTab, tabID)
	if d.sidePanelTab == tabID {
		d.sidePanelTab = ""
		d.sidePanel = ""
	}
}

// closeSidePanel hides the drawer and invalidates any directory listing that
// is still in flight. A late SFTP callback must not mutate the file panel
// after the drawer has been closed; reopening starts a fresh request.
func (d *desk) closeSidePanel() {
	if d.sidePanel == "" {
		return
	}
	d.sidePanel = ""
	d.filesSeq++
	d.filesLoading = false
}

// hostRail is the narrow icon rail on the right of the host workspace.
func (d *desk) hostRail(h HostSummary) ui.Element {
	if !hostproto.IsSSH(h.Protocol) && !hostproto.IsAgent(h.Protocol) {
		return ui.Element{}
	}

	return ui.Column().Style(s.Width(rightRailWidth), s.NoShrink(true), s.Height(s.Fill), s.Padding(4, 4), s.Gap(4), s.Background(s.Palette.
		Surface), s.BorderColor(s.Palette.
		Border), s.BorderWidth(1, 0, 0, 0)).
		Children(func() {
			railButton := func(icon *ui.SVG, label, panel string) {
				active := d.sidePanel == panel
				b := ui.Button("").Label(label).Tooltip(label).Style(s.Width(26), s.Height(26), s.Padding(0), s.Radius(7), s.Align(s.Center), s.Justify(s.Center))
				if active {
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Style(s.Background(s.Palette.Accent.Alpha(0.14)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.4)), s.TextColor(s.Palette.Accent))
				} else {
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Style(s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.TextColor(s.Palette.TextMuted))
				}
				b.Children(func() {
					ui.Icon(icon).Style(s.Width(15), s.Height(15))
				})
				// TODO(mygo 1.0): this handler changes d.sidePanel, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				b.OnClick(func() {
					if active {
						d.closeSidePanel()
					} else {
						d.sidePanel = panel
					}
				})
			}
			if hostproto.IsAgent(h.Protocol) {
				b := ui.Button("").Label(L("SFTP 文件")).Tooltip(L("Agent 主机不支持 SFTP")).Style(s.Width(26), s.Height(26), s.Padding(0), s.Radius(7), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.
					Background), s.BorderWidth(1), s.BorderColor(s.Palette.
					Border), s.TextColor(s.Palette.
					TextMuted))
				b.Children(func() {
					ui.Icon(iconTransfer).Style(s.Width(15), s.Height(15))
				})
				b.OnClick(func() {
					d.toast(L("Agent 主机不支持 SFTP；请使用 SSH 主机。"))
				})
				return
			}
			railButton(iconTransfer, L("SFTP 文件"), sidePanelFiles)
			railButton(iconActivity, L("主机概况"), sidePanelStats)
		})
}

// sidePanelView draws the drawer left of the icon rail. The rail itself stays
// visible while the panel is open so the same icon can close it again. The
// caller docks the panel as the second Split pane: opening it takes width from
// the terminal's right edge, never from its left origin, and the divider lets
// the user trade terminal columns for panel width.
func (d *desk) sidePanelView(h HostSummary) ui.Element {
	title := "SFTP"
	if hostproto.IsFTP(h.Protocol) {
		title = "FTP"
	}
	if hostproto.IsAgent(h.Protocol) {
		title = L("Agent 概况")
	}
	subtitle := hostProtocolLine(h)
	if d.sidePanel == sidePanelStats {
		if hostproto.IsAgent(h.Protocol) {
			title = L("Agent 概况")
			subtitle = L("MQTT 状态、CPU、内存与网络")
		} else {
			title = L("主机概况")
			subtitle = L("连接身份与 CPU、内存、磁盘、网络")
		}
	} else {
		if d.isTempHost(h.ID) {
			subtitle = L("临时 SSH") + " · " + hostProtocolLine(h)
		}
		if d.filesLoading {
			subtitle += L(" · 读取中…")
		} else if d.fileBusy != "" {
			subtitle += " · " + d.fileBusy
		} else if d.sidePanel == sidePanelFiles && d.tempTargetWaiting(h) {
			subtitle += L(" · 等待连接")
		}
	}
	return ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.BorderColor(s.Palette.
		Border), s.BorderWidth(1, 0, 0, 0)).Children(func() {
		ui.Row().Style(s.Padding(10, 10, 8, 10), s.Gap(6), s.Align(s.Center), s.BorderColor(s.Palette.
			Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if d.sidePanel == sidePanelFiles {
				ui.Icon(iconTransfer).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
			} else {
				ui.Icon(iconActivity).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
			}
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Text(title).Style(s.FontSize(12), s.FontWeight(s.Bold), s.SingleLine(true))
				ui.Text(subtitle).Style(s.FontSize(9), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
			if d.sidePanel == sidePanelStats && hostproto.IsSSH(h.Protocol) {
				iconButton(iconRefresh, L("刷新主机概况")).OnClick(func() {
					d.loadHostStats(h, true)
				})
			}
			iconButton(iconX, L("收起侧栏")).OnClick(func() {
				d.closeSidePanel()
			})
		})
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(10)).Children(func() {
			switch d.sidePanel {
			case sidePanelFiles:
				d.filesTab(h)
			case sidePanelStats:
				if hostproto.IsAgent(h.Protocol) {
					d.agentStatsPanel(h)
				} else {
					d.statsPanel(h)
				}
			}
		})
	})
}
