package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostdisplay"
	"github.com/wuhen8/fletra/internal/hostproto"
)

// switchSidePanelTo gives every terminal tab its own stats drawer state.
// SFTP lives in its own per-host windows, so only host overview is tab-bound.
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

// closeSidePanel hides the host overview drawer. SFTP windows are separate
// native windows and are closed by their own title-bar close button.
func (d *desk) closeSidePanel() {
	d.sidePanel = ""
}

// sidePanelView draws the host overview drawer left of the icon rail. The
// caller docks the panel as the second Split pane so opening it takes width
// from the terminal's right edge and the divider stays draggable.
func (d *desk) sidePanelView(h HostSummary) ui.Element {
	title := L("主机概况")
	subtitle := L("连接身份与 CPU、内存、磁盘、网络")
	if hostproto.IsAgent(h.Protocol) {
		title = L("Agent 概况")
		subtitle = L("MQTT 状态、CPU、内存与网络")
	}
	if !hostproto.IsAgent(h.Protocol) {
		subtitle = hostdisplay.ProtocolLine(h) + " · " + subtitle
	}
	return ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.BorderColor(s.Palette.
		Border), s.BorderWidth(1, 0, 0, 0)).Children(func() {
		ui.Row().Style(s.Padding(10, 10, 8, 10), s.Gap(6), s.Align(s.Center), s.BorderColor(s.Palette.
			Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Icon(iconActivity).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Text(title).Style(s.FontSize(12), s.FontWeight(s.Bold), s.SingleLine(true))
				ui.Text(subtitle).Style(s.FontSize(9), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
			if hostproto.IsSSH(h.Protocol) {
				iconButton(iconRefresh, L("刷新主机概况")).OnClick(func() {
					d.loadHostStats(h, true)
				})
			}
			iconButton(iconX, L("收起侧栏")).OnClick(func() {
				d.closeSidePanel()
			})
		})
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(10)).Children(func() {
			if hostproto.IsAgent(h.Protocol) {
				d.agentStatsPanel(h)
			} else {
				d.statsPanel(h)
			}
		})
	})
}
