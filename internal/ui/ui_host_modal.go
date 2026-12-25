package ui

import (
	"fmt"
	"strconv"

	"github.com/wuhen8/fletra/internal/hostdisplay"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
	"github.com/wuhen8/fletra/internal/serialport"
)

// hostModalView edits a host. The password fields start empty on purpose:
// the vault never reveals a stored secret to the interface.
func (d *desk) hostModalView() {
	if !d.hostModal {
		return
	}

	if d.hostForm.Protocol == ProtocolAgent {
		d.agentHostModalView()
		return
	}
	d.modalCard(modalOptions{
		Open:     &d.hostModal,
		Width:    580,
		Title:    ternary(d.hostForm.ID == "", L("新建主机"), L("编辑主机")),
		Subtitle: L("选择连接协议；SSH 可使用凭据库，Telnet 与串口使用终端，FTP 仅提供文件管理。"),
	}, func() {
		ui.Shortcut(ui.Cmd, ui.KeyS, func() { d.saveHost() })
		ui.Column().Style(s.Gap(12)).Children(func() {
			ui.Row().Style(s.Gap(10)).Children(func() {
				ui.Field(L("名称"), func() {
					d.textField(&d.hostForm.Name).Placeholder(L("生产 Web 服务器")).Style(s.Height(34)).Label(L("名称"))
				}).Style(s.Grow(1))
				ui.Field(L("分组"), func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						groups := d.hostGroups()
						ungrouped := L("未分组")
						opts := append([]string{ungrouped}, groups...)
						opt := d.hostForm.Group
						if opt == "" {
							opt = ungrouped
						}
						found := false
						for _, g := range opts {
							if g == opt {
								found = true
								break
							}
						}
						if !found {
							opts = append(opts, opt)
						}
						d.selectValue("host.group", opt, opts, func(v string) {
							opt = v
							if opt == ungrouped {
								d.hostForm.Group = ""
							} else {
								d.hostForm.Group = opt
							}
						}).Label(L("分组")).Style(s.Grow(1))
						ui.Button(L("新建")).OnClick(func() {
							d.promptNewGroup(func(name string) { d.hostForm.Group = name })
						})
					})
				}).Style(s.Grow(1))
			})
			protocolOpt := hostproto.Label(d.hostForm.Protocol)
			ui.Field(L("协议"), func() {
				d.selectValue("host.protocol", protocolOpt, []string{"SSH", "Telnet", L("串口"), "FTP"}, func(v string) {
					protocolOpt = v
					old := d.hostForm.Protocol
					switch protocolOpt {
					case "Telnet":
						d.hostForm.Protocol = ProtocolTelnet
					case L("串口"):
						d.hostForm.Protocol = ProtocolSerial
					case "FTP":
						d.hostForm.Protocol = ProtocolFTP
					default:
						d.hostForm.Protocol = ProtocolSSH
					}
					if old != d.hostForm.Protocol {
						switch d.hostForm.Protocol {
						case ProtocolSSH:
							if d.hostForm.Port == "" || d.hostForm.Port == "23" || d.hostForm.Port == "21" {
								d.hostForm.Port = "22"
							}
						case ProtocolTelnet:
							if d.hostForm.Port == "" || d.hostForm.Port == "22" || d.hostForm.Port == "21" {
								d.hostForm.Port = "23"
							}
						case ProtocolFTP:
							if d.hostForm.Port == "" || d.hostForm.Port == "22" || d.hostForm.Port == "23" {
								d.hostForm.Port = "21"
							}
						default:
							d.hostForm.Port = ""
						}
					}
					d.invalidateModalBody()
				}).Label(L("协议"))
			}).Description(d.protocolDescription())
			if d.hostForm.Protocol == ProtocolSSH {
				ui.Field(L("登录凭据"), func() {
					opts := []string{L("自定义（使用下面的用户名、密码或私钥）")}
					ids := []string{""}
					cur := 0
					for _, cv := range d.credentials {
						opts = append(opts, cv.Name+"（"+cv.Username+"）")
						ids = append(ids, cv.ID)
						if cv.ID == d.hostForm.CredentialID {
							cur = len(ids) - 1
						}
					}
					if d.hostForm.CredentialID != "" && cur == 0 {
						opts = append(opts, L("已失效的凭据"))
						ids = append(ids, d.hostForm.CredentialID)
						cur = len(ids) - 1
					}
					choice := opts[cur]
					d.selectValue("host.credential", choice, opts, func(v string) {
						choice = v
						for i, name := range opts {
							if name == choice {
								d.hostForm.CredentialID = ids[i]
								break
							}
						}
						d.invalidateModalBody()
					}).Label(L("登录凭据"))
				}).Description(L("选择凭据后，登录用户名、密码和私钥都使用该凭据；下面的主机字段不会生效。"))
				if d.hostForm.CredentialID != "" {
					if cv := d.credentialByID(d.hostForm.CredentialID); cv != nil {
						ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Padding(12, 10, 12, 10), s.Background(s.Palette.
							SurfaceHover), s.Radius(9)).Children(func() {
							ui.Icon(iconKey).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
							ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
								ui.Text(cv.Name).Style(s.FontSize(12), s.FontWeight(s.Bold))
								ui.Text(credentialSummaryText(*cv)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
							})
							ui.Button(L("管理凭据")).OnClick(func() {
								d.closeModal(&d.hostModal)
								d.openSettings()
							})
						})
					} else {
						ui.Text(L("所选凭据已被删除，请重新选择。")).Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
					}
				}
				ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
					ui.Field(L("主机地址"), func() {
						d.textField(&d.hostForm.Address).Placeholder(L("10.0.0.12 或 example.com")).Style(s.Height(34)).Label(L("主机地址"))
					}).Style(s.Grow(1))
					ui.Field(L("端口"), func() {
						d.textField(&d.hostForm.Port).Placeholder("22").Style(s.Height(34), s.Width(90)).Label(L("端口"))
					})
				})
				if d.hostForm.CredentialID == "" {
					ui.Field(L("登录用户"), func() {
						d.textField(&d.hostForm.Username).Placeholder(L("例如 deploy；填 root 则直接以 root 登录")).Style(s.Height(34)).Label(L("登录用户"))
					}).Description(L("用户名就是执行身份：root 直接以 root 执行，不需要 root 密码；普通用户由编排选择 root 执行时用下面的密码 su 提权。"))
					authOpt := hostdisplay.AuthModeLabel(d.hostForm.AuthMode)
					ui.Field(L("认证方式"), func() {
						d.selectValue("host.auth", authOpt, []string{L("自动（已配置凭据）"), L("仅密码"), L("仅密钥")}, func(v string) {
							authOpt = v
							d.hostForm.AuthMode = authModeFromLabel(authOpt)
							d.invalidateModalBody()
						}).Label(L("认证方式"))
					}).Description(L("自动模式只使用已配置的私钥和密码，不会探测系统默认身份。"))

					ui.Field(L("私钥文件"), func() {
						ui.Row().Style(s.Gap(8)).Children(func() {
							d.textField(&d.hostForm.KeyPath).Placeholder(L("留空使用默认凭据中的私钥")).Style(s.Height(34), s.Grow(1)).Label(L("私钥文件"))
							ui.Button(L("浏览…")).OnClick(func() {
								seq := d.hostFormSeq
								d.pickKey(&d.hostForm.KeyPath, func() bool { return d.hostModal && d.hostFormSeq == seq })
							})
						})
					})
					ui.Field(L("SSH 证书（可选）"), func() {
						ui.Row().Style(s.Gap(8)).Children(func() {
							d.textField(&d.hostForm.CertificatePath).Placeholder(L("留空自动查找 <私钥>-cert.pub")).Style(s.Height(34), s.Grow(1)).Label(L("SSH 证书"))
							ui.Button(L("浏览…")).OnClick(func() {
								seq := d.hostFormSeq
								d.pickCertificate(&d.hostForm.CertificatePath, func() bool { return d.hostModal && d.hostFormSeq == seq })
							})
						})
					}).Description(L("用于 CA 签发的 OpenSSH 证书；留空时自动读取私钥同目录的 -cert.pub。"))

					ui.Field(L("密码"), func() {
						ui.Row().Style(s.Gap(8)).Children(func() {
							pw := d.textField(&d.hostForm.Password)
							pw.Placeholder(d.passwordPlaceholder())
							pw.Style(s.Height(34), s.Grow(1)).Label(L("密码"))
							if !d.hostForm.ShowPassword {
								pw.Password(true)
							}
							ui.Checkbox(bindBool(&d.hostForm.ShowPassword), L("显示"))
						})
					}).Description(L("留空表示保持不变；新主机留空则使用默认密码。"))
					if d.hostForm.ID != "" {
						ui.Checkbox(bindBool(&d.hostForm.ClearPassword), L("清除这台主机已保存的密码"))
					}

					ui.Field(L("密钥口令"), func() {
						d.textField(&d.hostForm.Passphrase).Password(true).
							Placeholder(L("如私钥有口令，可在此填写")).Style(s.Height(34)).
							Label(L("密钥口令"))
					})
					if d.hostForm.ID != "" {
						ui.Checkbox(bindBool(&d.hostForm.ClearPassphrase), L("清除这台主机已保存的密钥口令"))
					}

				}
				ui.Field(L("跳板机（可选）"), func() {
					d.textField(&d.hostForm.ProxyJump).Placeholder(L("主机别名，或 user@bastion:22")).Style(s.Height(34)).Label(L("跳板机"))
				}).Description(L("通过跳板机建立 SSH 连接；可填已导入的主机别名或 user@host:port。"))

				ui.Field(L("代理命令（ProxyCommand，可选）"), func() {
					d.textField(&d.hostForm.ProxyCommand).Placeholder("ssh -W %h:%p bastion").Style(s.Height(34), s.Font("monospace")).Label(L("代理命令"))
					ui.Checkbox(bindBool(&d.hostForm.ProxyCommandEnabled), L("启用这条代理命令"))
				}).Description(L("启动本地程序，用它的标准输入/输出承载 SSH 流量；支持 %h、%p、%r、%% 占位符。启用后不能与跳板机或 SOCKS/HTTP 代理同时使用；未启用的命令不会阻断已配置的跳板机或 SOCKS/HTTP 代理。新填写或从 SSH 配置导入的命令默认不执行，勾选后才生效；SSH 配置中的命令只在主机首次导入时带入，之后同步不会覆盖主机里的命令。图形界面启动时建议填写程序完整路径。"))

				proxyOpts := []string{L("不使用"), "SOCKS5", "HTTP"}
				proxyIDs := []string{"", "socks5", "http"}
				proxyCur := 0
				for i, id := range proxyIDs {
					if id == d.hostForm.ProxyType {
						proxyCur = i
					}
				}
				proxyChoice := proxyOpts[proxyCur]
				ui.Field(L("代理服务器"), func() {
					d.selectValue("host.proxy_type", proxyChoice, proxyOpts, func(v string) {
						proxyChoice = v
						for i, name := range proxyOpts {
							if name == v {
								d.hostForm.ProxyType = proxyIDs[i]
								break
							}
						}
						d.invalidateModalBody()
					}).Label(L("代理类型"))
				}).Description(L("SSH 可经 SOCKS5 或 HTTP CONNECT 代理连接；留空为直连。代理与跳板机同时填写时，先连代理，再由第一级跳板机转发。"))
				if d.hostForm.ProxyType != "" {
					ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
						ui.Field(L("代理地址"), func() {
							d.textField(&d.hostForm.ProxyAddress).Placeholder("127.0.0.1").Style(s.Height(34)).Label(L("代理地址"))
						}).Style(s.Grow(1))
						ui.Field(L("代理端口"), func() {
							placeholder := "1080"
							if d.hostForm.ProxyType == "http" {
								placeholder = "8080"
							}
							d.textField(&d.hostForm.ProxyPort).Placeholder(placeholder).Style(s.Height(34), s.Width(100)).Label(L("代理端口"))
						})
					})
					ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
						ui.Field(L("代理用户名"), func() {
							d.textField(&d.hostForm.ProxyUsername).Placeholder(L("可选")).Style(s.Height(34)).Label(L("代理用户名"))
						}).Style(s.Grow(1))
						ui.Field(L("代理密码"), func() {
							pw := d.textField(&d.hostForm.ProxyPassword)
							if d.hostForm.HasProxyPassword {
								pw.Placeholder(L("已保存，留空保持不变"))
							} else {
								pw.Placeholder(L("可选"))
							}
							pw.Style(s.Height(34)).Label(L("代理密码"))
							if !d.hostForm.ShowProxyPassword {
								pw.Password(true)
							}
							ui.Checkbox(bindBool(&d.hostForm.ShowProxyPassword), L("显示"))
						}).Style(s.Grow(1))
					})
					if d.hostForm.ID != "" && d.hostForm.HasProxyPassword {
						ui.Checkbox(bindBool(&d.hostForm.ClearProxyPassword), L("清除已保存的代理密码"))
					}
				}

				ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
					ui.Field(L("保活间隔（秒）"), func() {
						d.textField(&d.hostForm.KeepAliveInterval).Placeholder("30").Style(s.Height(34)).Label(L("保活间隔（秒）"))
					}).Style(s.Width(170))
					ui.Field(L("保活失败次数"), func() {
						d.textField(&d.hostForm.KeepAliveCountMax).Placeholder("3").Style(s.Height(34)).Label(L("保活失败次数"))
					}).Style(s.Width(150))
				}).Description(L("每隔指定秒数发送一次 SSH 保活请求；连续失败达到设定次数后断开。填 0 关闭保活。"))

				ui.Field(L("登录后执行代码块"), func() {
					blocks := d.app.Store.Settings().CommandBlocks
					opts := []string{L("不执行")}
					ids := []string{""}
					cur := 0
					for _, block := range blocks {
						opts = append(opts, block.Name)
						ids = append(ids, block.ID)
						if block.ID == d.hostForm.LoginBlockID {
							cur = len(ids) - 1
						}
					}
					if d.hostForm.LoginBlockID != "" && cur == 0 {
						opts = append(opts, L("已删除的代码块"))
						ids = append(ids, d.hostForm.LoginBlockID)
						cur = len(ids) - 1
					}
					choice := opts[cur]
					d.selectValue("host.login_block", choice, opts, func(v string) {
						choice = v
						for i, name := range opts {
							if name == choice {
								d.hostForm.LoginBlockID = ids[i]
								break
							}
						}
					}).Label(L("登录后执行代码块"))
				}).Description(L("SSH 终端登录成功后自动执行一次，与手动点击代码块使用同一套解析和发送逻辑；只写入当前会话，不广播，失败会显示在终端和状态栏。"))

				ui.Field(L("root 执行密码（编排 su 用）"), func() {
					pw := d.textField(&d.hostForm.RootPassword)
					pw.Placeholder(ternary(d.hostForm.ID == "", L("输入 root 密码"), L("已保存的 root 密码不会显示；留空表示不修改")))
					pw.Style(s.Height(34)).
						Label(L("root 执行密码"))
					if !d.hostForm.ShowRootPassword {
						pw.Password(true)
					}
					ui.Checkbox(bindBool(&d.hostForm.ShowRootPassword), L("显示"))
				}).Description(L("只在编排选择 root 执行、且登录用户不是 root 时通过 su 使用；终端不用这个密码。登录用户填 root 时无需填写。"))
				if d.hostForm.ID != "" {
					ui.Checkbox(bindBool(&d.hostForm.ClearRootPassword), L("清除这台主机已保存的 root 执行密码"))
				}

			} else if d.hostForm.Protocol == ProtocolFTP {
				ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
					ui.Field(L("主机地址"), func() {
						d.textField(&d.hostForm.Address).Placeholder(L("10.0.0.12 或 ftp.example.com")).Style(s.Height(34)).Label(L("主机地址"))
					}).Style(s.Grow(1))
					ui.Field(L("端口"), func() {
						d.textField(&d.hostForm.Port).Placeholder("21").Style(s.Height(34), s.Width(90)).Label(L("端口"))
					})
				})
				ui.Field(L("用户名"), func() {
					d.textField(&d.hostForm.Username).Placeholder(L("留空为匿名登录")).Style(s.Height(34)).Label(L("用户名"))
				})
				ui.Field(L("密码"), func() {
					ui.Row().Style(s.Gap(8)).Children(func() {
						pw := d.textField(&d.hostForm.Password)
						pw.Placeholder(d.passwordPlaceholder())
						pw.Style(s.Height(34), s.Grow(1)).Label(L("密码"))
						if !d.hostForm.ShowPassword {
							pw.Password(true)
						}
						ui.Checkbox(bindBool(&d.hostForm.ShowPassword), L("显示"))
					})
				})
				if d.hostForm.ID != "" {
					ui.Checkbox(bindBool(&d.hostForm.ClearPassword), L("清除这台主机已保存的密码"))
				}
				ui.Checkbox(bindBool(&d.hostForm.FTPS), L("使用 FTPS（显式 TLS）"))
				ui.Text(L("连接后发送 AUTH TLS 并校验证书；服务器需支持显式 FTPS。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			} else if d.hostForm.Protocol == ProtocolTelnet {
				ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
					ui.Field(L("主机地址"), func() {
						d.textField(&d.hostForm.Address).Placeholder(L("10.0.0.12 或 example.com")).Style(s.Height(34)).Label(L("主机地址"))
					}).Style(s.Grow(1))
					ui.Field(L("端口"), func() {
						d.textField(&d.hostForm.Port).Placeholder("23").Style(s.Height(34), s.Width(90)).Label(L("端口"))
					})
				})
				ui.Text(L("Telnet 不加密传输，也不支持主机密钥校验。登录用户名和密码由远端提示，在终端中输入。")).
					Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			} else {
				ui.Field(L("串口设备"), func() {
					ui.Row().Style(s.Gap(8)).Children(func() {
						d.textField(&d.hostForm.SerialPort).Placeholder("COM3 或 /dev/ttyUSB0").Style(s.Height(34), s.Grow(1)).Label(L("串口设备"))
						ui.Button(L("扫描")).OnClick(func() {
							d.serialPorts = serialport.Candidates()
							if len(d.serialPorts) == 0 {
								d.toastErr(L("未检测到串口设备，请手动填写设备路径"))
							}
						})
					})
				}).Description(L("Windows 常见 COM1–COM256；Linux 常见 /dev/ttyUSB*、/dev/ttyACM*；macOS 常见 /dev/cu.*。"))
				if len(d.serialPorts) > 0 {
					ui.Field(L("检测到的串口"), func() {
						opt := d.hostForm.SerialPort
						opts := append([]string(nil), d.serialPorts...)
						found := false
						for _, p := range opts {
							if p == opt {
								found = true
								break
							}
						}
						if !found {
							opts = append([]string{opt}, opts...)
						}
						d.selectValue("host.serial_port", opt, opts, func(v string) {
							opt = v
							d.hostForm.SerialPort = opt
						}).Label(L("检测到的串口"))
					})
				}
				ui.Row().Style(s.Gap(10)).Children(func() {
					ui.Field(L("波特率"), func() {
						d.selectValue("host.serial_baud", d.hostForm.SerialBaud, []string{"1200", "2400", "4800", "9600", "19200", "38400", "57600", "115200", "230400"}, func(v string) { d.hostForm.SerialBaud = v }).Label(L("波特率"))
					}).Style(s.Grow(1))
					ui.Field(L("数据位"), func() {
						d.selectValue("host.serial_databits", d.hostForm.SerialDataBits, []string{"5", "6", "7", "8"}, func(v string) { d.hostForm.SerialDataBits = v }).Label(L("数据位"))
					}).Style(s.Grow(1))
					ui.Field(L("停止位"), func() {
						d.selectValue("host.serial_stopbits", d.hostForm.SerialStopBits, []string{"1", "2"}, func(v string) { d.hostForm.SerialStopBits = v }).Label(L("停止位"))
					}).Style(s.Grow(1))
				})
				ui.Row().Style(s.Gap(10)).Children(func() {
					parityOpt := hostproto.SerialParityLabel(d.hostForm.SerialParity)
					ui.Field(L("校验位"), func() {
						d.selectValue("host.serial_parity", parityOpt, []string{L("无校验"), L("奇校验"), L("偶校验")}, func(v string) {
							parityOpt = v
							d.hostForm.SerialParity = hostproto.SerialParityValue(parityOpt)
						}).Label(L("校验位"))
					}).Style(s.Grow(1))
					flowOpt := hostproto.SerialFlowLabel(d.hostForm.SerialFlow)
					ui.Field(L("流控"), func() {
						d.selectValue("host.serial_flow", flowOpt, []string{L("无流控"), L("硬件 RTS/CTS"), L("软件 XON/XOFF")}, func(v string) {
							flowOpt = v
							d.hostForm.SerialFlow = hostproto.SerialFlowValue(flowOpt)
						}).Label(L("流控"))
					}).Style(s.Grow(1))
				})
			}
			if d.hostForm.Err != "" {
				ui.Text(d.hostForm.Err).Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
			}
		})

	}, func() {
		ui.Text(L("上下滚动查看完整设置")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Grow(1))
		modalCancelButton(d, func() { d.closeModal(&d.hostModal) })
		ui.PrimaryButton(ternary(d.hostForm.ID == "", L("添加主机"), L("保存修改"))).OnClick(func() {
			d.saveHost()
		})
	})
}

func ternary[T any](cond bool, a, b T) T {
	if cond {
		return a
	}
	return b
}

func (d *desk) protocolDescription() string {
	switch d.hostForm.Protocol {
	case ProtocolTelnet:
		return L("Telnet 为明文协议，连接后在终端内完成远端登录提示。")
	case ProtocolSerial:
		return L("串口连接本机设备，仅提供终端，不支持 FTP/SFTP、批量与编排。")
	case ProtocolFTP:
		if d.hostForm.FTPS {
			return L("FTPS 使用显式 TLS 和被动模式，仅提供文件管理。")
		}
		return L("FTP 为明文协议，使用被动模式，仅提供文件管理。")
	default:
		return L("SSH 使用凭据库或主机自己的密码、私钥登录。")
	}
}

func (d *desk) passwordPlaceholder() string {
	if d.hostForm.ID != "" {
		return L("已保存的密码不会显示；留空表示不修改")
	}
	if d.hostForm.Protocol == ProtocolFTP {
		return L("无密码或匿名登录可留空")
	}
	return L("留空使用默认密码")
}

func authModeFromLabel(label string) string {
	switch {
	case labelIs(label, "仅密码"):
		return AuthPassword
	case labelIs(label, "仅密钥"):
		return AuthKey
	default:
		return AuthAuto
	}
}

func (d *desk) openNewHost() {
	d.hostForm = hostForm{
		Protocol:          ProtocolSSH,
		Port:              "22",
		AuthMode:          AuthAuto,
		KeepAliveInterval: "30",
		KeepAliveCountMax: "3",
		SerialBaud:        "115200",
		SerialDataBits:    "8",
		SerialStopBits:    "1",
		SerialParity:      SerialParityNone,
		SerialFlow:        SerialFlowNone,
	}
	d.serialPorts = serialport.Candidates()
	d.hostFormSeq++
	d.hostModal = true
	d.invalidateModals()
}

func (d *desk) editHost(h HostSummary) {
	protocol := hostproto.ProtocolOf(h)
	port := h.Port
	if port == 0 {
		port = hostproto.DefaultPort(protocol)
	}
	baud, bits, stop := h.SerialBaud, h.SerialDataBits, h.SerialStopBits
	if baud == 0 {
		baud = 115200
	}
	if bits == 0 {
		bits = 8
	}
	if stop == 0 {
		stop = 1
	}
	parity, flow := h.SerialParity, h.SerialFlow
	if parity == "" {
		parity = SerialParityNone
	}
	if flow == "" {
		flow = SerialFlowNone
	}
	d.hostForm = hostForm{
		ID:                  h.ID,
		Name:                h.Name,
		Group:               h.Group,
		Protocol:            protocol,
		AgentID:             h.AgentID,
		Address:             h.Address,
		Port:                ternary(protocol == ProtocolSerial, "", fmt.Sprintf("%d", port)),
		SerialPort:          h.SerialPort,
		SerialBaud:          fmt.Sprintf("%d", baud),
		SerialDataBits:      fmt.Sprintf("%d", bits),
		SerialStopBits:      fmt.Sprintf("%d", stop),
		SerialParity:        parity,
		SerialFlow:          flow,
		Username:            ternary(h.StoredUsername != "", h.StoredUsername, h.Username),
		CredentialID:        h.CredentialID,
		AuthMode:            h.AuthMode,
		KeyPath:             h.KeyPath,
		CertificatePath:     h.CertificatePath,
		ProxyJump:           h.ProxyJump,
		ProxyCommand:        h.ProxyCommand,
		ProxyCommandEnabled: h.ProxyCommandEnabled,
		ProxyType:           h.ProxyType,
		ProxyAddress:        h.ProxyAddress,
		ProxyPort:           ternary(h.ProxyPort > 0, fmt.Sprintf("%d", h.ProxyPort), ""),
		ProxyUsername:       h.ProxyUsername,
		HasProxyPassword:    h.HasProxyPassword,
		FTPS:                h.FTPS,
		KeepAliveInterval:   keepAliveIntervalValue(h),
		KeepAliveCountMax:   keepAliveCountValue(h),
		LoginBlockID:        h.LoginBlockID,
	}
	d.serialPorts = serialport.Candidates()
	d.hostFormSeq++
	d.hostModal = true
	d.invalidateModals()
}

func keepAliveIntervalValue(h HostSummary) string {
	if h.KeepAliveDisabled {
		return "0"
	}
	if h.KeepAliveInterval > 0 {
		return strconv.Itoa(h.KeepAliveInterval)
	}
	return "30"
}

func keepAliveCountValue(h HostSummary) string {
	if h.KeepAliveCountMax > 0 {
		return strconv.Itoa(h.KeepAliveCountMax)
	}
	return "3"
}
