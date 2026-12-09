package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/agentproto"
)

func (d *desk) settingsAgentPanel(c *ui.Context) {
	t := c.Theme()
	state := d.app.Agents.BrokerState()
	pubKey, keyErr := d.app.Agents.EnsureMasterKey()

	card(c, func() {
		settingsCardHeader(c, iconActivity, L("MQTT Agent 自动发现"), L("Agent 连上 Broker 后会自动上报状态；Fletra 订阅 sys/+/status 并自动建立主机"), nil)
		ui.Checkbox(c, &d.settings.MQTTEnabled, L("启用 MQTT Agent 自动发现"))
		ui.Field(c, L("Broker 地址"), func() {
			ui.TextInput(c, &d.settings.MQTTBrokerURL).Height(34).
				Placeholder("ssl://broker.example.com:8883").Label(L("MQTT Broker 地址"))
		}).Description(L("支持 tcp://、ssl://、wss://；不写协议时默认 tcp://。TLS 证书由下面的 CA 或系统根证书校验。"))
		ui.Row(c).Gap(10).Children(func() {
			ui.Field(c, L("Client ID"), func() {
				ui.TextInput(c, &d.settings.MQTTClientID).Height(34).
					Placeholder(L("留空自动生成")).Label(L("MQTT Client ID"))
			}).Grow(1)
			ui.Field(c, L("用户名"), func() {
				ui.TextInput(c, &d.settings.MQTTUsername).Height(34).
					Placeholder(L("可选")).Label(L("MQTT 用户名"))
			}).Grow(1)
		})
		ui.Field(c, L("密码"), func() {
			ui.Row(c).Gap(8).Children(func() {
				pw := ui.TextInput(c, &d.mqttPassword).Height(34).
					Placeholder(ternary(d.app.Store.Vault().Has(mqttPasswordKey()), L("已保存，留空不修改"), L("可选"))).
					Label(L("MQTT 密码")).Grow(1)
				if !d.mqttShowPassword {
					pw.Password()
				}
				ui.Checkbox(c, &d.mqttShowPassword, L("显示"))
			})
		})
		if d.app.Store.Vault().Has(mqttPasswordKey()) {
			ui.Checkbox(c, &d.mqttClearPassword, L("清除已保存的 MQTT 密码"))
		}
		ui.Field(c, L("CA 证书"), func() {
			ui.Row(c).Gap(8).Children(func() {
				ui.TextInput(c, &d.settings.MQTTCACert).Height(34).
					Placeholder(L("留空使用系统根证书")).Label(L("MQTT CA 证书")).Grow(1)
				if ui.Button(c, L("浏览…")).Clicked() {
					d.pickFile(&d.settings.MQTTCACert, L("选择 MQTT CA 证书"))
				}
			})
		}).Description(L("自签 Broker 可填写 PEM 证书；不要在校验失败时直接跳过证书校验。"))
		ui.Checkbox(c, &d.settings.MQTTInsecureSkipVerify, L("跳过 TLS 证书校验（不安全）"))
		ui.Row(c).Gap(10).AlignItems(ui.End).Children(func() {
			ui.Field(c, L("一次性命令超时"), func() {
				timeout := strconv.Itoa(d.settings.MQTTCommandTimeoutSec)
				if timeout == "" || timeout == "0" {
					timeout = "30"
				}
				opts := []string{"10", "30", "60", "120", "300"}
				known := false
				for _, v := range opts {
					if v == timeout {
						known = true
					}
				}
				if !known {
					opts = append([]string{timeout}, opts...)
				}
				if ui.Select(c, &timeout, opts).Label(L("一次性命令超时（秒）")).Changed() {
					v, _ := strconv.Atoi(timeout)
					d.settings.MQTTCommandTimeoutSec = v
				}
			}).Grow(1)
			ui.Field(c, L("默认分组"), func() {
				ui.TextInput(c, &d.settings.MQTTDefaultGroup).Height(34).
					Placeholder("mqtt_agents").Label(L("Agent 默认分组"))
			}).Grow(1)
		})
		ui.Text(c, L("保留给兼容的一次性命令；交互式终端不受这个超时限制。")).FontSize(10).TextColor(t.TextMuted)
		ui.Text(c, L("Broker 建议启用 TLS 和账号/ACL：状态消息没有签名，任何能向 sys/+/status 发布的人都能出现在主机列表；只有下发命令使用 Ed25519 签名。")).FontSize(10).TextColor(t.Warning)
		divider(c)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, L("连接状态")).FontSize(11).TextColor(t.TextMuted).Width(106)
			ui.Badge(c, agentBrokerLabel(state)).Background(statusColor(c, agentBrokerStatus(state)).Alpha(0.12)).TextColor(statusColor(c, agentBrokerStatus(state)))
			ui.Text(c, fmt.Sprintf(L("已发现 %d 台 Agent"), state.AgentCount)).FontSize(10).TextColor(t.TextMuted).Grow(1)
			if ui.Button(c, L("保存 MQTT 设置")).Clicked() {
				if d.saveSettings(true) {
					d.settingsMsg = L("MQTT 设置已保存")
				}
			}
			if ui.Button(c, L("重新连接")).Clicked() {
				d.app.Agents.Restart()
				d.settingsMsg = L("MQTT 正在重新连接")
			}
		})
		if d.settingsErr != "" {
			ui.Text(c, d.settingsErr).FontSize(10).TextColor(t.Danger).MaxLines(2)
		} else if d.settingsMsg != "" {
			ui.Text(c, d.settingsMsg).FontSize(10).TextColor(t.TextMuted)
		}
		if state.Error != "" {
			ui.Text(c, state.Error).FontSize(10).TextColor(t.Danger).Selectable()
		}
	})

	card(c, func() {
		settingsCardHeader(c, iconShield, L("Agent 主密钥"), L("Agent 用这个 Ed25519 公钥验签；私钥只保存在本机保险库"), nil)
		if keyErr != nil {
			ui.Text(c, keyErr.Error()).FontSize(11).TextColor(t.Danger).Selectable()
		} else {
			ui.Text(c, L("把下面的公钥填到每台 Agent 的 AGENT_MASTER_PUBKEY，Agent 才会执行 Fletra 发出的命令。Agent 端至少还需要设置 MQTT_BROKER_URL；用户名、密码和 CA 按 Broker 配置。")).FontSize(10).TextColor(t.TextMuted)
			ui.Text(c, L("命令签名带 ±300 秒时间窗，请保持 Fletra 与 Agent 的时钟同步。")).FontSize(10).TextColor(t.TextMuted)
			ui.Row(c).Padding(10, 12).Gap(8).AlignItems(ui.Center).Radius(8).Background(t.Background).Border(1, t.Border).Children(func() {
				ui.Text(c, valueOr(pubKey, L("尚未生成"))).Font("monospace").FontSize(10).Grow(1).Selectable().SingleLine()
				if iconButton(c, iconCopy, L("复制公钥")).Clicked() && pubKey != "" {
					c.WriteClipboard(pubKey)
					d.toast(L("公钥已复制"))
				}
			})
			ui.Text(c, L("如果 Agent 已经在使用旧公钥，不要点重新生成；请把对应的旧私钥填到下面导入，Agent 不用改 AGENT_MASTER_PUBKEY。")).FontSize(10).TextColor(t.Warning)
			ui.Field(c, L("手工填写主私钥"), func() {
				ui.Row(c).Gap(8).Children(func() {
					key := ui.TextInput(c, &d.agentKeyInput).Height(34).
						Placeholder(L("64 或 128 个十六进制字符的私钥")).Label(L("Agent 主私钥")).Grow(1)
					if !d.agentKeyShow {
						key.Password()
					}
					ui.Checkbox(c, &d.agentKeyShow, L("显示"))
				})
			}).Description(L("支持 32 字节种子（64 个 hex 字符）或 64 字节完整私钥（128 个 hex 字符），可带 0x 前缀和空白；导入后会显示对应公钥。这里必须填私钥，不是 Agent 上的 AGENT_MASTER_PUBKEY 公钥。"))
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if ui.Button(c, L("导入并保存")).Clicked() {
					d.importAgentMasterKey()
				}
				if d.agentKeyMsg != "" {
					ui.Text(c, d.agentKeyMsg).FontSize(10).TextColor(ternary(d.agentKeyErr, t.Danger, t.TextMuted)).Grow(1).MaxLines(2).Selectable()
				}
			})
			divider(c)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, L("重新生成会使所有已配置的 Agent 拒绝新命令，必须重新给每台 Agent 配置新公钥。")).FontSize(10).TextColor(t.Danger).Grow(1)
				if ui.Button(c, L("重新生成密钥对")).Clicked() {
					d.confirm = confirmState{
						Danger:       true,
						Open:         true,
						Title:        L("重新生成 Agent 主密钥？"),
						Message:      L("旧公钥会立即失效；所有 Agent 都要重新配置新的 AGENT_MASTER_PUBKEY。只是恢复旧 Agent 时请用上面的手工导入。"),
						ConfirmLabel: L("重新生成"),
						Action: func() {
							go func() {
								defer d.recoverBackground("ui_agent_settings")
								newKey, err := d.app.Agents.RegenerateMasterKey()
								d.update(func() {
									if err != nil {
										d.toastErr(err.Error())
										return
									}
									d.agentKeyMsg = L("已生成新的 Agent 公钥：") + newKey
									d.agentKeyErr = false
									d.toast(L("新的 Agent 公钥已生成：") + newKey)
								})
							}()
						},
					}
				}
			})
		}
	})

	card(c, func() {
		settingsCardHeader(c, iconRefresh, L("已忽略的 Agent"), L("隐藏的 Agent 不会再自动出现在主机列表"), nil)
		ignored := d.app.Store.Settings().MQTTIgnoredAgents
		ui.Text(c, fmt.Sprintf(L("当前已忽略 %d 个 Agent ID。"), len(ignored))).FontSize(11).TextColor(t.TextMuted)
		if len(ignored) > 0 {
			ui.Row(c).Padding(10).Gap(6).Radius(8).Background(t.Background).Children(func() {
				ui.Text(c, strings.Join(ignored, "  ")).Font("monospace").FontSize(10).TextColor(t.TextMuted).Selectable()
			})
			if ui.Button(c, L("恢复所有已忽略 Agent")).Clicked() {
				if err := d.app.Agents.RestoreIgnoredAgents(); err != nil {
					d.toastErr(err.Error())
					return
				}
				d.settings = d.app.Store.Settings()
				d.reloadHosts()
				d.toast(L("已恢复自动发现"))
			}
		}
		ui.Text(c, L("在主机的行内「隐藏 Agent」按钮或右键菜单点「隐藏 Agent」会加入这个列表；恢复后，已经上报过的 Agent 会立即回到主机列表。")).FontSize(10).TextColor(t.TextMuted)
	})

}

func (d *desk) importAgentMasterKey() {
	raw := strings.TrimSpace(d.agentKeyInput)
	if raw == "" {
		d.agentKeyErr = true
		d.agentKeyMsg = L("请先粘贴 Agent 主私钥")
		return
	}
	pub, err := d.app.Agents.SetMasterKey(raw)
	if err != nil {
		d.agentKeyErr = true
		d.agentKeyMsg = err.Error()
		return
	}
	d.agentKeyInput = ""
	d.agentKeyShow = false
	d.agentKeyErr = false
	d.agentKeyMsg = L("已导入 Agent 主密钥，当前公钥：") + pub
	d.toast(L("Agent 主密钥已导入"))
}

func agentBrokerStatus(state agentproto.AgentBrokerState) string {
	switch state.State {
	case "connected":
		return "online"
	case "connecting":
		return "connecting"
	case "disabled":
		return "offline"
	default:
		return "error"
	}
}
