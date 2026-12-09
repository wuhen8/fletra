package main

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/agentproto"
	"github.com/wuhen8/fletra/internal/hostproto"
)

func (d *desk) syncAgentStatuses() {
	state := d.app.agents.BrokerState()
	connected := state.State == "connected"
	for _, h := range d.hosts {
		if !hostproto.IsAgent(h.Protocol) {
			continue
		}
		snap, ok := d.app.agents.Snapshot(h.AgentID)
		st := "waiting"
		if ok {
			if snap.Online && connected {
				st = "online"
			} else {
				st = "offline"
			}
		} else if !connected && state.State != "disabled" {
			st = "offline"
		}
		d.status[h.ID] = st
	}
}

func (d *desk) agentStatsPanel(c *ui.Context, h HostSummary) {
	t := c.Theme()
	snap, ok := d.app.agents.Snapshot(h.AgentID)
	broker := d.app.agents.BrokerState()
	status := d.status[h.ID]

	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Gap(10).Children(func() {
			ui.Column(c).Padding(12).Gap(8).Radius(12).Background(t.Surface).Border(1, t.Border).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Badge(c, statusText(status)).Background(statusColor(c, status).Alpha(0.12)).TextColor(statusColor(c, status))
					ui.Badge(c, "MQTT").Background(t.Accent.Alpha(0.10)).TextColor(t.Accent)
					ui.Text(c, L("最近上报 ")+agentLastSeen(snap, ok)).FontSize(10).TextColor(t.TextMuted).Grow(1).SingleLine()
				})
				ui.Text(c, hostProtocolLine(h)).Font("monospace").FontSize(10).TextColor(t.TextMuted).SingleLine().Selectable()
			})

			if broker.State == "error" || broker.State == "disabled" {
				ui.Row(c).Padding(9, 10).Gap(7).AlignItems(ui.Center).Radius(9).
					Background(t.Danger.Alpha(0.08)).Border(1, t.Danger.Alpha(0.22)).Children(func() {
					ui.Icon(c, iconAlert).Size(14, 14).TextColor(t.Danger)
					ui.Text(c, ternary(broker.State == "disabled", L("MQTT Agent 未启用。"), L("Broker 异常：")+broker.Error)).FontSize(10).TextColor(t.Danger).Grow(1)
					if ui.Button(c, L("设置")).Clicked() {
						d.settingsTab = "agent"
						d.openSettings()
					}
				})
			}

			ui.Row(c).Gap(8).Children(func() {
				d.agentMetricCard(c, L("CPU"), agentPercent(snap, ok, true), L("系统占用"), t.Accent)
				d.agentMetricCard(c, L("内存"), agentPercent(snap, ok, false), L("系统占用"), t.Warning)
			})
			ui.Row(c).Gap(8).Children(func() {
				d.agentMetricCard(c, L("运行时长"), agentUptime(snap, ok), L("Agent 启动至今"), t.Success)
				d.agentMetricCard(c, L("操作系统"), agentOS(snap, ok), L("架构 ")+agentArch(snap, ok), t.TextMuted)
			})

			d.agentInfoCard(c, L("网络"), []agentInfoRow{
				{Label: L("内网 IP"), Value: valueOr(agentLocalIP(snap, ok), L("等待上报"))},
				{Label: L("公网 IPv4"), Value: valueOr(agentPublicIPv4(snap, ok), L("未上报"))},
				{Label: L("公网 IPv6"), Value: valueOr(agentPublicIPv6(snap, ok), L("未上报"))},
			})
			d.agentInfoCard(c, L("硬件"), []agentInfoRow{
				{Label: L("CPU 型号"), Value: valueOr(agentCPUModel(snap, ok), L("等待全量上报"))},
				{Label: L("CPU 核数"), Value: agentCores(snap, ok)},
				{Label: L("内存总量"), Value: valueOr(agentMemTotal(snap, ok), L("等待全量上报"))},
			})
			d.agentInfoCard(c, L("身份与能力"), []agentInfoRow{
				{Label: L("Agent ID"), Value: valueOr(h.AgentID, L("未知"))},
				{Label: L("Agent 版本"), Value: valueOr(snap.Status.Version, L("未上报"))},
				{Label: L("交互终端"), Value: ternary(snap.Status.Pty, L("已启用"), L("需要更新 Agent"))},
				{Label: L("文件传输"), Value: L("不可用（Agent 无 SFTP）")},
				{Label: L("Broker"), Value: agentBrokerLabel(broker)},
			})

			ui.Column(c).Gap(7).Children(func() {
				if ui.Button(c, L("编辑 Agent")).Clicked() {
					d.editHost(h)
				}
				if ui.Button(c, L("MQTT 设置")).Clicked() {
					d.settingsTab = "agent"
					d.openSettings()
				}
				if ui.Button(c, L("隐藏 Agent")).Clicked() {
					d.confirmDeleteHost(h)
				}
			})
			ui.Text(c, L("Agent 只提供交互终端；SFTP、文件传输与批量上传不在 Agent 路径中。")).FontSize(10).TextColor(t.TextMuted)
		})
	})
}

func (d *desk) agentMetricCard(c *ui.Context, label, value, note string, color ui.Color) {
	t := c.Theme()
	ui.Column(c).Grow(1).Padding(14, 14, 13, 14).Gap(4).Radius(12).Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Text(c, label).FontSize(10).Bold().TextColor(t.TextMuted)
		ui.Text(c, value).FontSize(22).Bold().TextColor(color).SingleLine()
		ui.Text(c, note).FontSize(9).TextColor(t.TextMuted).SingleLine()
	})
}

type agentInfoRow struct {
	Label string
	Value string
}

func (d *desk) agentInfoCard(c *ui.Context, title string, rows []agentInfoRow) {
	t := c.Theme()
	ui.Column(c).Grow(1).Padding(13).Gap(7).Radius(12).Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Text(c, title).FontSize(11).Bold().TextColor(t.TextMuted)
		for _, row := range rows {
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Text(c, row.Label).FontSize(10).TextColor(t.TextMuted).Width(64)
				ui.Text(c, row.Value).Font("monospace").FontSize(10).TextColor(t.Text).Grow(1).SingleLine().Selectable().Tooltip(row.Value)
			})
		}
	})
}

func (d *desk) agentHostModalView(c *ui.Context) {
	t := c.Theme()
	modalCard(c, modalOptions{
		Open:     &d.hostModal,
		Width:    560,
		Title:    L("编辑 Agent"),
		Subtitle: L("Agent 主机由 MQTT 自动发现。这里只修改显示名称和分组，不改变 Agent ID 或 MQTT 连接。"),
	}, func() {
		c.OnWindowShortcut(ui.Cmd, ui.KeyS, func() { d.saveHost() })
		ui.Row(c).Gap(10).Children(func() {
			ui.Field(c, L("名称"), func() {
				ui.TextInput(c, &d.hostForm.Name).Height(34).Placeholder(L("Agent 名称")).Label(L("名称"))
			}).Grow(1)
			ui.Field(c, L("分组"), func() {
				group := d.hostForm.Group
				if group == "" {
					group = L("未分组")
				}
				opts := append([]string{L("未分组")}, d.hostGroups()...)
				if !containsSSHGroup(opts, group) {
					opts = append(opts, group)
				}
				if ui.Select(c, &group, opts).Label(L("分组")).Changed() {
					if group == L("未分组") {
						d.hostForm.Group = ""
					} else {
						d.hostForm.Group = group
					}
				}
			}).Grow(1)
		})
		ui.Row(c).Gap(10).Children(func() {
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, L("Agent ID")).FontSize(10).TextColor(t.TextMuted)
				ui.Text(c, valueOr(d.hostForm.AgentID, L("未知"))).Font("monospace").FontSize(12).Selectable()
			})
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, L("协议")).FontSize(10).TextColor(t.TextMuted)
				ui.Text(c, "MQTT Agent").FontSize(12).Bold()
			})
		})
		if d.hostForm.Err != "" {
			ui.Text(c, d.hostForm.Err).FontSize(11).TextColor(t.Danger).Selectable()
		}
	}, func() {
		if d.hostForm.ID != "" {
			ui.Text(c, L("删除会隐藏这台 Agent；可在 MQTT 设置中恢复已忽略的 Agent。")).FontSize(10).TextColor(t.TextMuted).Grow(1)
		} else {
			modalSpacer(c)
		}
		modalCancelButton(c, func() { d.hostModal = false })
		if ui.PrimaryButton(c, L("保存")).Clicked() {
			d.saveHost()
		}
	})
}

func agentLastSeen(snap agentproto.AgentSnapshot, ok bool) string {
	if !ok || snap.LastSeen.IsZero() {
		return L("尚未收到")
	}
	return snap.LastSeen.Format("15:04:05")
}

func agentPercent(snap agentproto.AgentSnapshot, ok bool, cpu bool) string {
	if !ok {
		return "—"
	}
	if cpu {
		return fmt.Sprintf("%.1f%%", snap.Status.CPUPercent)
	}
	return fmt.Sprintf("%.1f%%", snap.Status.MemPercent)
}

func agentUptime(snap agentproto.AgentSnapshot, ok bool) string {
	if !ok || snap.Status.Uptime <= 0 {
		return "—"
	}
	d := time.Duration(snap.Status.Uptime) * time.Second
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh %dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dd %dh", int(d.Hours())/24, int(d.Hours())%24)
}

func agentOS(snap agentproto.AgentSnapshot, ok bool) string {
	if !ok || snap.Status.OS == "" {
		return "—"
	}
	return snap.Status.OS
}

func agentArch(snap agentproto.AgentSnapshot, ok bool) string {
	if !ok || snap.Status.Arch == "" {
		return "—"
	}
	return snap.Status.Arch
}

func agentLocalIP(snap agentproto.AgentSnapshot, ok bool) string {
	if !ok {
		return ""
	}
	return snap.Status.LocalIP
}

func agentPublicIPv4(snap agentproto.AgentSnapshot, ok bool) string {
	if !ok {
		return ""
	}
	return snap.Status.PublicIPv4
}

func agentPublicIPv6(snap agentproto.AgentSnapshot, ok bool) string {
	if !ok {
		return ""
	}
	return snap.Status.PublicIPv6
}

func agentCPUModel(snap agentproto.AgentSnapshot, ok bool) string {
	if !ok {
		return ""
	}
	return snap.Status.CPUModel
}

func agentCores(snap agentproto.AgentSnapshot, ok bool) string {
	if !ok || snap.Status.CPUCores <= 0 {
		return "—"
	}
	return fmt.Sprintf("%d", snap.Status.CPUCores)
}

func agentMemTotal(snap agentproto.AgentSnapshot, ok bool) string {
	if !ok {
		return ""
	}
	return snap.Status.MemTotal
}

func agentBrokerLabel(state agentproto.AgentBrokerState) string {
	switch state.State {
	case "connected":
		return L("已连接")
	case "connecting":
		return L("连接中")
	case "disabled":
		return L("未启用")
	case "error":
		return L("异常")
	default:
		return L("未连接")
	}
}

// agentOutputForDisplay keeps a very large command result from freezing the
// native text layout. The broker still receives the full payload.
func agentOutputForDisplay(out string) string {
	const maxRunes = 50000
	if len(out) <= maxRunes {
		return out
	}
	runes := []rune(out)
	if len(runes) <= maxRunes {
		return out
	}
	return string(runes[:maxRunes]) + "\n" + L("…（输出过长，已截断）")
}
