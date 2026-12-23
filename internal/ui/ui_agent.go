package ui

import (
	"fmt"
	"time"

	"github.com/wuhen8/fletra/internal/hostdisplay"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/agentproto"
	"github.com/wuhen8/fletra/internal/hostproto"
)

func (d *desk) syncAgentStatuses() {
	state := d.app.Agents.BrokerState()
	connected := state.State == "connected"
	for _, h := range d.hosts {
		if !hostproto.IsAgent(h.Protocol) {
			continue
		}
		snap, ok := d.app.Agents.Snapshot(h.AgentID)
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

func (d *desk) agentStatsPanel(h HostSummary) {
	snap, ok := d.app.Agents.Snapshot(h.AgentID)
	broker := d.app.Agents.BrokerState()
	status := d.status[h.ID]

	d.scrollPane("ui_agent.go:1").Style(s.Grow(1)).Children(func() {
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Column().Style(s.Padding(12), s.Gap(8), s.Radius(12), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Badge(statusText(status)).Style(s.Background(statusColor(status).Alpha(0.12)), s.TextColor(statusColor(status)))
					ui.Badge("MQTT").Style(s.Background(s.Palette.Accent.Alpha(0.10)), s.TextColor(s.Palette.Accent))
					ui.Text(L("最近上报 ")+agentLastSeen(snap, ok)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.SingleLine(true))
				})
				ui.Text(hostdisplay.ProtocolLine(h)).Style(s.Font("monospace"), s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Selectable()
			})

			if broker.State == "error" || broker.State == "disabled" {
				ui.Row().Style(s.Padding(9, 10), s.Gap(7), s.Align(s.Center), s.Radius(9), s.Background(s.Palette.
					Danger.Alpha(0.08)), s.BorderWidth(1), s.BorderColor(s.Palette.
					Danger.Alpha(0.22))).Children(func() {
					ui.Icon(iconAlert).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Danger))
					ui.Text(ternary(broker.State == "disabled", L("MQTT Agent 未启用。"), L("Broker 异常：")+broker.Error)).Style(s.FontSize(10), s.TextColor(s.Palette.Danger), s.Grow(1))
					ui.Button(L("设置")).OnClick(func() {
						d.setSettingsTab("agent")
						d.openSettings()
					})
				})
			}

			ui.Row().Style(s.Gap(8)).Children(func() {
				d.agentMetricCard(L("CPU"), agentPercent(snap, ok, true), L("系统占用"), s.Palette.Accent)
				d.agentMetricCard(L("内存"), agentPercent(snap, ok, false), L("系统占用"), s.Palette.Warning)
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				d.agentMetricCard(L("运行时长"), agentUptime(snap, ok), L("Agent 启动至今"), s.Palette.Success)
				d.agentMetricCard(L("操作系统"), agentOS(snap, ok), L("架构 ")+agentArch(snap, ok), s.Palette.TextMuted)
			})

			d.agentInfoCard(L("网络"), []agentInfoRow{
				{Label: L("内网 IP"), Value: valueOr(agentLocalIP(snap, ok), L("等待上报"))},
				{Label: L("公网 IPv4"), Value: valueOr(agentPublicIPv4(snap, ok), L("未上报"))},
				{Label: L("公网 IPv6"), Value: valueOr(agentPublicIPv6(snap, ok), L("未上报"))},
			})
			d.agentInfoCard(L("硬件"), []agentInfoRow{
				{Label: L("CPU 型号"), Value: valueOr(agentCPUModel(snap, ok), L("等待全量上报"))},
				{Label: L("CPU 核数"), Value: agentCores(snap, ok)},
				{Label: L("内存总量"), Value: valueOr(agentMemTotal(snap, ok), L("等待全量上报"))},
			})
			d.agentInfoCard(L("身份与能力"), []agentInfoRow{
				{Label: L("Agent ID"), Value: valueOr(h.AgentID, L("未知"))},
				{Label: L("Agent 版本"), Value: valueOr(snap.Status.Version, L("未上报"))},
				{Label: L("交互终端"), Value: ternary(snap.Status.Pty, L("已启用"), L("需要更新 Agent"))},
				{Label: L("文件传输"), Value: L("不可用（Agent 无 SFTP）")},
				{Label: L("Broker"), Value: agentBrokerLabel(broker)},
			})

			ui.Column().Style(s.Gap(7)).Children(func() {
				ui.Button(L("编辑 Agent")).OnClick(func() {
					d.editHost(h)
				})
				ui.Button(L("MQTT 设置")).OnClick(func() {
					d.setSettingsTab("agent")
					d.openSettings()
				})
				ui.Button(L("隐藏 Agent")).OnClick(func() {
					d.confirmDeleteHost(h)
				})
			})
			ui.Text(L("Agent 只提供交互终端；SFTP、文件传输与批量上传不在 Agent 路径中。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		})
	})
}

func (d *desk) agentMetricCard(label, value, note string, color s.Color) {
	ui.Column().Style(s.Grow(1), s.Padding(14, 14, 13, 14), s.Gap(4), s.Radius(12), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Text(label).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
		ui.Text(value).Style(s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(color), s.SingleLine(true))
		ui.Text(note).Style(s.FontSize(9), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	})
}

type agentInfoRow struct {
	Label string
	Value string
}

func (d *desk) agentInfoCard(title string, rows []agentInfoRow) {
	ui.Column().Style(s.Grow(1), s.Padding(13), s.Gap(7), s.Radius(12), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Text(title).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
		for _, row := range rows {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Text(row.Label).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Width(64))
				ui.Text(row.Value).Style(s.Font("monospace"), s.FontSize(10), s.TextColor(s.Palette.Text), s.Grow(1), s.SingleLine(true)).Selectable().Tooltip(row.Value)
			})
		}
	})
}

func (d *desk) agentHostModalView() {
	d.modalCard(modalOptions{
		Open:     &d.hostModal,
		Width:    560,
		Title:    L("编辑 Agent"),
		Subtitle: L("Agent 主机由 MQTT 自动发现。这里只修改显示名称和分组，不改变 Agent ID 或 MQTT 连接。"),
	}, func() {
		ui.Shortcut(ui.Cmd, ui.KeyS, func() { d.saveHost() })
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Field(L("名称"), func() {
				d.textField(&d.hostForm.Name).Placeholder(L("Agent 名称")).Style(s.Height(34)).Label(L("名称"))
			}).Style(s.Grow(1))
			ui.Field(L("分组"), func() {
				group := d.hostForm.Group
				if group == "" {
					group = L("未分组")
				}
				opts := append([]string{L("未分组")}, d.hostGroups()...)
				if !containsSSHGroup(opts, group) {
					opts = append(opts, group)
				}
				d.selectValue("agent.group", group, opts, func(v string) {
					group = v
					if group == L("未分组") {
						d.hostForm.Group = ""
					} else {
						d.hostForm.Group = group
					}
				}).Label(L("分组"))
			}).Style(s.Grow(1))
		})
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
				ui.Text(L("Agent ID")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				ui.Text(valueOr(d.hostForm.AgentID, L("未知"))).Style(s.Font("monospace"), s.FontSize(12)).Selectable()
			})
			ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
				ui.Text(L("协议")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				ui.Text("MQTT Agent").Style(s.FontSize(12), s.FontWeight(s.Bold))
			})
		})
		if d.hostForm.Err != "" {
			ui.Text(d.hostForm.Err).Style(s.FontSize(11), s.TextColor(s.Palette.Danger)).Selectable()
		}
	}, func() {
		if d.hostForm.ID != "" {
			ui.Text(L("删除会隐藏这台 Agent；可在 MQTT 设置中恢复已忽略的 Agent。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Grow(1))
		} else {
			modalSpacer()
		}
		modalCancelButton(d, func() { d.hostModal = false })
		ui.PrimaryButton(L("保存")).OnClick(func() {
			d.saveHost()
		})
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
