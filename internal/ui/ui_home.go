package ui

import (
	"fmt"
	"strings"

	"github.com/wuhen8/fletra/internal/hostdisplay"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
)

func (d *desk) openHost(id string) {
	d.invalidateTerminalFrames()
	defer d.trimTerminalFrameCaches()
	d.section = "hosts"
	// If this host's only terminal lives in a detached window, bring that
	// window forward rather than silently opening a second shell for the same
	// host in the main window.
	if d.firstHostTab(id) == nil && d.focusDetachedHost(id) {
		return
	}
	d.screen = screenHost
	d.termFocus = "host"
	d.current = id
	d.ensureHostTab(id)
	if tab := d.hostTabForSession(d.currentSession); tab == nil || tab.HostID != id {
		if first := d.firstHostTab(id); first != nil {
			d.currentSession = tabSession(*first)
		}
	}
	if tab := d.currentHostTab(); tab != nil {
		d.switchSidePanelTo(tab.ID)
	} else {
		d.switchSidePanelTo("host:" + id)
	}
	if h, ok := d.host(id); ok {
		if hostproto.IsAgent(h.Protocol) || !hostproto.IsSSH(h.Protocol) {
			d.closeSidePanel()
		}
	}
	if h, ok := d.host(id); ok && hostproto.IsFTP(h.Protocol) {
		d.screen = screenHost
	}
	if tab := d.currentHostTab(); tab != nil {
		d.lastTermTab = tab.ID
	} else {
		d.lastTermTab = "host:" + id
	}
	d.resetFilePanelForHost(id)
	delete(d.connInfo, id)
	if ts := d.terms[d.currentSession]; ts != nil {
		ts.wantFocus = true
		if ts.connInfo.Ok {
			d.connInfo[id] = ts.connInfo
		}
	}
	if d.sidePanel == "files" && !d.filesLoaded {
		d.loadFiles(id, d.filesDir)
	}
}

func (d *desk) overviewView() {
	d.scrollPane("ui_app.go:1").Style(s.Grow(1), s.Padding(22), s.Gap(16)).Children(func() {
		// Hero
		hero := ui.Column().Style(s.Padding(26), s.Gap(14), s.Radius(18), ui.GradientFill(ui.LinearGradient{Angle: 125, From: s.Palette.
			Accent.Alpha(0.14), To: s.Palette.
			Surface}), s.BorderWidth(1), s.BorderColor(s.Palette.
			Accent.Alpha(0.22))).Children(func() {
			ui.Text(L("编排写内容，任务选主机")).Style(s.FontSize(24), s.FontWeight(s.Bold))
			ui.Text(L("编排包保存脚本、输入文件和结果路径；任务选择编排包与主机，保存后可反复运行。日志按任务名称和 ID 生成。")).
				Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.MaxLines(3))
			ui.Row().Style(s.Gap(8)).Children(func() {
				primaryIconButton(iconLayers, L("新建编排包")).OnClick(func() {
					d.newFlow()
				})
				labeledIconButton(iconPlay, L("任务中心")).OnClick(func() {
					d.openTasks()
				})
				labeledIconButton(iconTerminal, L("本地终端")).OnClick(func() {
					d.openLocalTerminal()
				})
			})
		})
		_ = hero

		ui.Dynamic(func() {
			d.hostStatusVer.Get()
			ui.Row().Style(s.Gap(12)).Children(func() {
				d.statCard(L("主机"), fmt.Sprintf("%d", len(d.hosts)), L("已纳管"))
				d.statCard(L("已连接"), fmt.Sprintf("%d", d.connectedCount()), L("当前会话"))
				d.statCard(L("任务"), fmt.Sprintf("%d", len(d.tasks)), L("可重复运行"))
				if d.settings.LogEnabled {
					d.statCard(L("执行日志"), L("已开启"), L("设置中管理"))
				} else {
					d.statCard(L("执行日志"), L("已关闭"), L("设置中可开启"))
				}
			})
		})

		// Hosts
		card(func() {
			ui.Dynamic(func() {
				d.hostStatusVer.Get()
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					sectionTitle(L("主机"), fmt.Sprintf(L("%d 台主机，按分组与名称排序"), len(d.hosts)))
					ui.Row().Style(s.Grow(1))
					if len(d.hosts) > 0 {
						ui.Button(L("全选")).OnClick(func() {
							for _, h := range d.filteredHosts() {
								d.hostSelection().Add(h.ID)
							}
							d.multiSelecting = d.hostSelection().Len() > 0
						})
						ui.Button(L("清空")).OnClick(func() {
							d.clearHostSelection()
						})
					}
				})
				if len(d.hosts) == 0 {
					d.emptyHosts()
					return
				}
				d.overviewHostsTable()
			})
		})

		ui.Row().Style(s.Gap(12)).Children(func() {
			ui.Column().Style(s.Grow(1)).Children(func() {
				card(func() {
					ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
						ui.Row().Style(s.Width(34), s.Height(34), s.Radius(9), s.Background(s.Palette.Accent.Alpha(0.12)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Icon(iconSettings).Style(s.Width(19), s.Height(19), s.TextColor(s.Palette.Accent))
						})
						ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
							ui.Text(L("运行设置")).Style(s.FontSize(14), s.FontWeight(s.Bold))
							ui.Text(L("日志、SSH 配置同步与凭据库")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						})
					})
					ui.Text(d.settingsSummary()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Text(d.settingsTerminalSummary()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					ui.Text(d.settingsSSHSummary()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					ui.Row().Children(func() {
						ui.Button(L("打开设置")).OnClick(func() {
							d.openSettings()
						})
					})
				})
			})
			ui.Column().Style(s.Grow(1)).Children(func() {
				card(func() {
					ui.Text(L("编排与任务")).Style(s.FontSize(14), s.FontWeight(s.Bold))
					d.flowRow("1", L("编排包"), L("脚本、输入文件、结果路径；可导出给别人"))
					d.flowRow("2", L("任务"), L("选择编排包，再按分组或单机选择主机"))
					d.flowRow("3", L("运行"), L("保存后可重复执行，日志按任务名称和 ID 生成"))
				})
			})
		})
	})
}

func valueOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func (d *desk) connectedCount() int {
	n := 0
	for _, h := range d.hosts {
		if d.status[h.ID] == "connected" {
			n++
		}
	}
	return n
}

func (d *desk) statCard(label, value, hint string) {
	ui.Column().Style(s.Grow(1), s.Padding(16), s.Gap(4), s.Radius(14), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border), s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 14, Spread: 0, Color: s.RGBA(24, 21, 30, 0.05)})).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		ui.Text(value).Style(s.FontSize(19), s.FontWeight(s.Bold), s.SingleLine(true))
		ui.Text(hint).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
	})
}

func (d *desk) flowRow(n, title, desc string) {
	ui.Row().Style(s.Gap(9), s.Align(s.Center)).Children(func() {
		ui.Row().Style(s.Width(22), s.Height(22), s.Radius(11), s.Background(s.Palette.Accent.Alpha(0.12)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text(n).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
			ui.Text(title).Style(s.FontSize(12), s.FontWeight(s.Bold))
			ui.Text(desc).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
	})
}

func (d *desk) overviewHostsTable() {
	c := ui.Current()
	hosts := d.hosts
	const rowH float32 = 44
	type hostCol struct {
		title  string
		width  float32
		align  s.Alignment
		hidden bool
	}
	cols := []hostCol{
		{title: L("主机"), align: s.Start},
		{title: L("分组"), width: 100, align: s.Start},
		{title: L("认证"), width: 104, align: s.Start},
		{title: L("状态"), width: 100, align: s.Start},
		{title: L("主机密钥"), width: 200, align: s.Start},
		{title: L("操作"), width: 110, align: s.Start},
	}
	if w := c.Size().Get().Width; w < 1250 {
		cols[1].width = 86
		cols[2].width = 88
		cols[3].width = 88
		cols[4].width = 128
		cols[5].width = 96
		if w < 1040 {
			cols[4].hidden = true
		}
		if w < 900 {
			cols[1].hidden = true
		}
	}
	visible := make([]int, 0, len(cols))
	nativeCols := make([]ui.TableColumn, 0, len(cols))
	for i, col := range cols {
		if col.hidden {
			continue
		}
		visible = append(visible, i)
		nativeCols = append(nativeCols, ui.TableColumn{
			Title: col.title, Width: col.width, Align: col.align, Fixed: true,
		})
	}
	table := ui.Table(hosts, func(h HostSummary) string { return h.ID }, nativeCols, func(h HostSummary, vcol int) {
		d.withViewLock(func() { d.hostTableCell(hosts, visible, h, vcol) })
	})
	d.hostTableEl = table.Element
	table.Select(d.hostTableSelection()).
		RowHeight(rowH).
		RoundRows().
		RowLabel(func(h HostSummary) string { return h.Name })
	table.Rows.KeepAccent().
		SelectionColor(s.Palette.Accent.Alpha(0.18)).
		SelectionTextColor(s.Palette.Text)
	table.OnActivate(func(h HostSummary) {
		d.tableActivated = true
		d.openHostDoubleClick(h)
	})
	tableHeight := float32(36 + rowH*float32(len(hosts)))
	if tableHeight < 150 {
		tableHeight = 150
	}
	if tableHeight > 250 {
		tableHeight = 250
	}
	table.Style(s.Height(tableHeight))
}

func (d *desk) hostTableCell(hosts []HostSummary, visible []int, h HostSummary, vcol int) {
	col := visible[vcol]
	st := d.status[h.ID]
	textColor, mutedColor := s.Palette.Text, s.Palette.TextMuted
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		switch col {
		case 0:
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(5, 5)).Children(func() {
				hostProtocolTile(hostproto.ProtocolOf(h), st, false)
				ui.Column().Style(s.Gap(1)).Children(func() {
					ui.Text(h.Name).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(textColor), s.SingleLine(true))
					ui.Text(hostTileDetail(h)).Style(s.FontSize(10), s.TextColor(mutedColor), s.SingleLine(true)).
						Tooltip(hostdisplay.ProtocolLine(h))
				})
			})
		case 1:
			ui.Text(valueOr(h.Group, "—")).Style(s.FontSize(11), s.TextColor(mutedColor), s.SingleLine(true))
		case 2:
			ui.Row().Style(s.Padding(2, 0)).Children(func() {
				pill(hostdisplay.AuthShort(h), s.Palette.Accent)
			})
		case 3:
			ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
				hostPresenceDot(st)
				color := hostPresenceColor(st)
				ui.Text(statusText(st)).Style(s.FontSize(11), s.TextColor(color))
			})
		case 4:
			fp := "—"
			if hostproto.ProtocolOf(h) == ProtocolSSH {
				fp = hostdisplay.ShortFingerprint(h.Fingerprint)
			}
			ui.Text(fp).Style(s.Font("monospace"), s.FontSize(10), s.TextColor(mutedColor), s.SingleLine(true))
		case 5:
			ui.Row().Style(s.Gap(3), s.Align(s.Center)).Children(func() {
				openLabel := L("连接")
				if hostproto.IsFTP(h.Protocol) {
					openLabel = L("打开")
				}
				d.markTableAction(ui.Button(openLabel).OnClick(func() {
					d.openHostPrimary(h)
				}))
				deleteIcon, deleteLabel := iconTrash, L("删除主机")
				if hostproto.IsAgent(h.Protocol) {
					deleteIcon, deleteLabel = iconEyeOff, L("隐藏 Agent")
				}
				d.markTableAction(iconButton(deleteIcon, deleteLabel).OnClick(func() {
					d.confirmDeleteHosts([]string{h.ID})
				}))
			})
		}
	})
}

func statusText(st string) string {
	switch st {
	case "connected":
		return L("已连接")
	case "online":
		return L("在线")
	case "offline":
		return L("离线")
	case "waiting":
		return L("等待上报")
	case "connecting":
		return L("连接中")
	case "error":
		return L("失败")
	default:
		return L("未连接")
	}
}

func (d *desk) emptyHosts() {
	ui.Column().Style(s.Padding(28, 32), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Row().Style(s.Width(44), s.Height(44), s.Radius(22), s.Background(s.Palette.Accent.Alpha(0.1)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(iconServer).Style(s.Width(22), s.Height(22), s.TextColor(s.Palette.Accent))
		})
		ui.Text(L("还没有主机")).Style(s.FontSize(15), s.FontWeight(s.Bold))
		ui.Text(L("先添加一台服务器，再选择凭据或填写密码/私钥，即可自动登录。")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Gap(8)).Children(func() {
			primaryIconButton(iconPlus, L("添加第一台主机")).OnClick(func() {
				d.openNewHost()
			})
			labeledIconButton(iconSettings, L("设置同步")).OnClick(func() {
				d.openSettings()
			})
		})
	})
}

// auxView ties an auxiliary native window to its own version signal. MyGo 1.0
// runs a view once, so a window that built its content without reading a
// signal would keep the state it opened with (for example, the editor's
// loading placeholder). Each window has its own signal: a signal belongs to
// the window that reads it, and rebuilding one window must not re-enter
// another window's engine.
func auxView(ver *ui.Signal[int], build func()) {
	ui.Dynamic(func() {
		ver.Get()
		build()
	})
}
