package ui

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/agentproto"
)

func (d *desk) settingsAgentPanel() {
	c := ui.Current()
	state := d.app.Agents.BrokerState()
	pubKey, keyErr := d.app.Agents.EnsureMasterKey()

	card(func() {
		settingsCardHeader(iconActivity, L("MQTT Agent 自动发现"), L("Agent 连上 Broker 后会自动上报状态；Fletra 订阅 sys/+/status 并自动建立主机"), nil)
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep d.settings.MQTTEnabled in a *ui.Signal and pass it
		ui.Checkbox(bindBool(&d.settings.MQTTEnabled), L("启用 MQTT Agent 自动发现"))
		ui.Field(L("Broker 地址"), func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.settings.MQTTBrokerURL in a *ui.Signal and pass it
			ui.TextInput(bindStr(&d.settings.MQTTBrokerURL)).
				Placeholder("ssl://broker.example.com:8883").Style(s.Height(34)).
				Label(L("MQTT Broker 地址"))
		}).Description(L("支持 tcp://、ssl://、wss://；不写协议时默认 tcp://。TLS 证书由下面的 CA 或系统根证书校验。"))
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Field(L("Client ID"), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.settings.MQTTClientID in a *ui.Signal and pass it
				ui.TextInput(bindStr(&d.settings.MQTTClientID)).
					Placeholder(L("留空自动生成")).Style(s.Height(34)).
					Label(L("MQTT Client ID"))
			}).Style(s.Grow(1))
			ui.Field(L("用户名"), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.settings.MQTTUsername in a *ui.Signal and pass it
				ui.TextInput(bindStr(&d.settings.MQTTUsername)).
					Placeholder(L("可选")).Style(s.Height(34)).
					Label(L("MQTT 用户名"))
			}).Style(s.Grow(1))
		})
		ui.Field(L("密码"), func() {
			ui.Row().Style(s.Gap(8)).Children(func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.mqttPassword in a *ui.Signal and pass it
				pw := ui.TextInput(bindStr(&d.mqttPassword))
				pw.Placeholder(ternary(d.app.Store.Vault().Has(mqttPasswordKey()), L("已保存，留空不修改"), L("可选")))
				pw.Style(s.Height(34), s.Grow(1)).Label(L("MQTT 密码"))
				if !d.mqttShowPassword {
					pw.Password(true)
				}
				// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep d.mqttShowPassword in a *ui.Signal and pass it
				ui.Checkbox(bindBool(&d.mqttShowPassword), L("显示"))
			})
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if d.app.Store.Vault().Has(mqttPasswordKey()) {
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep d.mqttClearPassword in a *ui.Signal and pass it
			ui.Checkbox(bindBool(&d.mqttClearPassword), L("清除已保存的 MQTT 密码"))
		}
		ui.Field(L("CA 证书"), func() {
			ui.Row().Style(s.Gap(8)).Children(func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.settings.MQTTCACert in a *ui.Signal and pass it
				ui.TextInput(bindStr(&d.settings.MQTTCACert)).
					Placeholder(L("留空使用系统根证书")).Style(s.Height(34), s.Grow(1)).Label(L("MQTT CA 证书"))
				ui.Button(L("浏览…")).OnClick(func() {
					d.pickFile(&d.settings.MQTTCACert, L("选择 MQTT CA 证书"))
				})
			})
		}).Description(L("自签 Broker 可填写 PEM 证书；不要在校验失败时直接跳过证书校验。"))
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep d.settings.MQTTInsecureSkipVerify in a *ui.Signal and pass it
		ui.Checkbox(bindBool(&d.settings.MQTTInsecureSkipVerify), L("跳过 TLS 证书校验（不安全）"))
		ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
			ui.Field(L("一次性命令超时"), func() {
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
				// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep timeout in a *ui.Signal and pass it
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				ui.Select(bindStr(&timeout), opts).Label(L("一次性命令超时（秒）"))
				{
					v, _ := strconv.Atoi(timeout)
					d.settings.MQTTCommandTimeoutSec = v
				}
			}).Style(s.Grow(1))
			ui.Field(L("默认分组"), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.settings.MQTTDefaultGroup in a *ui.Signal and pass it
				ui.TextInput(bindStr(&d.settings.MQTTDefaultGroup)).
					Placeholder("mqtt_agents").Style(s.Height(34)).
					Label(L("Agent 默认分组"))
			}).Style(s.Grow(1))
		})
		ui.Text(L("保留给兼容的一次性命令；交互式终端不受这个超时限制。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		ui.Text(L("Broker 建议启用 TLS 和账号/ACL：状态消息没有签名，任何能向 sys/+/status 发布的人都能出现在主机列表；只有下发命令使用 Ed25519 签名。")).Style(s.FontSize(10), s.TextColor(s.Palette.Warning))
		divider()
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(L("连接状态")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Width(106))
			// TODO(mygo 1.0): .Background(statusColor(agentBrokerStatus(state)).Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(statusColor(agentBrokerStatus(state))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Badge(agentBrokerLabel(state)).Style(s.Background(statusColor(agentBrokerStatus(state)).Alpha(0.12)), s.TextColor(statusColor(agentBrokerStatus(state))))
			ui.Textf(L("已发现 %d 台 Agent"), state.AgentCount).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Grow(1))
			// TODO(mygo 1.0): this handler changes d.settingsMsg, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(L("保存 MQTT 设置")).OnClick(func() {
				if d.saveSettings(true) {
					d.settingsMsg = L("MQTT 设置已保存")
				}
			})
			ui.Button(L("重新连接")).OnClick(func() {
				d.app.Agents.Restart()
				d.settingsMsg = L("MQTT 正在重新连接")
			})
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if d.settingsErr != "" {
			ui.Text(d.settingsErr).Style(s.FontSize(10), s.TextColor(s.Palette.Danger), s.MaxLines(2))
		} else if d.settingsMsg != "" {
			ui.Text(d.settingsMsg).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if state.Error != "" {
			ui.Text(state.Error).Style(s.FontSize(10), s.TextColor(s.Palette.Danger)).Selectable()
		}
	})

	card(func() {
		settingsCardHeader(iconShield, L("Agent 主密钥"), L("Agent 用这个 Ed25519 公钥验签；私钥只保存在本机保险库"), nil)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if keyErr != nil {
			ui.Text(keyErr.Error()).Style(s.FontSize(11), s.TextColor(s.Palette.Danger)).Selectable()
		} else {
			ui.Text(L("把下面的公钥填到每台 Agent 的 AGENT_MASTER_PUBKEY，Agent 才会执行 Fletra 发出的命令。Agent 端至少还需要设置 MQTT_BROKER_URL；用户名、密码和 CA 按 Broker 配置。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			ui.Text(L("命令签名带 ±300 秒时间窗，请保持 Fletra 与 Agent 的时钟同步。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			ui.Row().Style(s.Padding(10, 12), s.Gap(8), s.Align(s.Center), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
				ui.Text(valueOr(pubKey, L("尚未生成"))).Style(s.Font("monospace"), s.FontSize(10), s.Grow(1), s.SingleLine(true)).Selectable()
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if iconButton(iconCopy, L("复制公钥")).Clicked() && pubKey != "" {
					c.WriteClipboard(pubKey)
					d.toast(L("公钥已复制"))
				}
			})
			ui.Text(L("如果 Agent 已经在使用旧公钥，不要点重新生成；请把对应的旧私钥填到下面导入，Agent 不用改 AGENT_MASTER_PUBKEY。")).Style(s.FontSize(10), s.TextColor(s.Palette.Warning))
			ui.Field(L("手工填写主私钥"), func() {
				ui.Row().Style(s.Gap(8)).Children(func() {
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.agentKeyInput in a *ui.Signal and pass it
					key := ui.TextInput(bindStr(&d.agentKeyInput))
					key.Placeholder(L("64 或 128 个十六进制字符的私钥"))
					key.Style(s.Height(34), s.Grow(1)).Label(L("Agent 主私钥"))
					if !d.agentKeyShow {
						key.Password(true)
					}
					// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep d.agentKeyShow in a *ui.Signal and pass it
					ui.Checkbox(bindBool(&d.agentKeyShow), L("显示"))
				})
			}).Description(L("支持 32 字节种子（64 个 hex 字符）或 64 字节完整私钥（128 个 hex 字符），可带 0x 前缀和空白；导入后会显示对应公钥。这里必须填私钥，不是 Agent 上的 AGENT_MASTER_PUBKEY 公钥。"))
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Button(L("导入并保存")).OnClick(func() {
					d.importAgentMasterKey()
				})
				if d.agentKeyMsg != "" {
					// TODO(mygo 1.0): .TextColor(ternary(d.agentKeyErr, s.Palette.Danger, s.Palette.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(d.agentKeyMsg).Style(s.FontSize(10), s.TextColor(ternary(d.agentKeyErr, s.Palette.Danger, s.Palette.TextMuted)), s.Grow(1), s.MaxLines(2)).Selectable()
				}
			})
			divider()
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(L("重新生成会使所有已配置的 Agent 拒绝新命令，必须重新给每台 Agent 配置新公钥。")).Style(s.FontSize(10), s.TextColor(s.Palette.Danger), s.Grow(1))
				// TODO(mygo 1.0): this handler changes d.confirm, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button(L("重新生成密钥对")).OnClick(func() {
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
				})
			})
		}
	})

	card(func() {
		settingsCardHeader(iconRefresh, L("已忽略的 Agent"), L("隐藏的 Agent 不会再自动出现在主机列表"), nil)
		ignored := d.app.Store.Settings().MQTTIgnoredAgents
		ui.Textf(L("当前已忽略 %d 个 Agent ID。"), len(ignored)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(ignored) > 0 {
			ui.Row().Style(s.Padding(10), s.Gap(6), s.Radius(8), s.Background(s.Palette.Background)).Children(func() {
				ui.Text(strings.Join(ignored, "  ")).Style(s.Font("monospace"), s.FontSize(10), s.TextColor(s.Palette.TextMuted)).Selectable()
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
			if ui.Button(L("恢复所有已忽略 Agent")).Clicked() {
				if err := d.app.Agents.RestoreIgnoredAgents(); err != nil {
					d.toastErr(err.Error())
					return
				}
				d.settings = d.app.Store.Settings()
				d.reloadHosts()
				d.toast(L("已恢复自动发现"))
			}
		}
		ui.Text(L("在主机的行内「隐藏 Agent」按钮或右键菜单点「隐藏 Agent」会加入这个列表；恢复后，已经上报过的 Agent 会立即回到主机列表。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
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
