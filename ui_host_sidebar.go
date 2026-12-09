package main

import (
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
func (d *desk) hostRail(c *ui.Context, h HostSummary) ui.Element {
	if !hostproto.IsSSH(h.Protocol) && !hostproto.IsAgent(h.Protocol) {
		return ui.Element{}
	}
	t := c.Theme()
	return ui.Column(c).Width(rightRailWidth).Shrink(0).FillHeight().Padding(4, 4).Gap(4).
		Background(t.Surface).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).
		Children(func() {
			railButton := func(icon *ui.SVG, label, panel string) {
				active := d.sidePanel == panel
				b := ui.Button(c, "").Label(label).Tooltip(label).Size(26, 26).Padding(0).Radius(7).
					AlignItems(ui.Center).Justify(ui.Center)
				if active {
					b.Background(t.Accent.Alpha(0.14)).Border(1, t.Accent.Alpha(0.4)).TextColor(t.Accent)
				} else {
					b.Background(t.Background).Border(1, t.Border).TextColor(t.TextMuted)
				}
				b.Children(func() {
					ui.Icon(c, icon).Size(15, 15)
				})
				if b.Clicked() {
					if active {
						d.closeSidePanel()
					} else {
						d.sidePanel = panel
					}
				}
			}
			if hostproto.IsAgent(h.Protocol) {
				b := ui.Button(c, "").Label(L("SFTP 文件")).Tooltip(L("Agent 主机不支持 SFTP")).Size(26, 26).Padding(0).Radius(7).
					AlignItems(ui.Center).Justify(ui.Center).
					Background(t.Background).Border(1, t.Border).TextColor(t.TextMuted)
				b.Children(func() {
					ui.Icon(c, iconTransfer).Size(15, 15)
				})
				if b.Clicked() {
					d.toast(L("Agent 主机不支持 SFTP；请使用 SSH 主机。"))
				}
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
func (d *desk) sidePanelView(c *ui.Context, h HostSummary) ui.Element {
	t := c.Theme()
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
	return ui.Column(c).Fill().Background(t.Background).
		BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		ui.Row(c).Padding(10, 10, 8, 10).Gap(6).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			if d.sidePanel == sidePanelFiles {
				ui.Icon(c, iconTransfer).Size(16, 16).TextColor(t.Accent)
			} else {
				ui.Icon(c, iconActivity).Size(16, 16).TextColor(t.Accent)
			}
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, title).FontSize(12).Bold().SingleLine()
				ui.Text(c, subtitle).FontSize(9).TextColor(t.TextMuted).SingleLine()
			})
			if d.sidePanel == sidePanelStats && hostproto.IsSSH(h.Protocol) {
				if iconButton(c, iconRefresh, L("刷新主机概况")).Clicked() {
					d.loadHostStats(h, true)
				}
			}
			if iconButton(c, iconX, L("收起侧栏")).Clicked() {
				d.closeSidePanel()
			}
		})
		ui.Column(c).Grow(1).FillWidth().Padding(10).Children(func() {
			switch d.sidePanel {
			case sidePanelFiles:
				d.filesTab(c, h)
			case sidePanelStats:
				if hostproto.IsAgent(h.Protocol) {
					d.agentStatsPanel(c, h)
				} else {
					d.statsPanel(c, h)
				}
			}
		})
	})
}
