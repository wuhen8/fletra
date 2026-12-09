package ui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
	"github.com/wuhen8/fletra/internal/serialport"
	"github.com/wuhen8/fletra/internal/term"
)

func (d *desk) hostView(c *ui.Context) {
	h, ok := d.host(d.current)
	if !ok {
		d.screen = screenOverview
		d.overviewView(c)
		return
	}
	if hostproto.IsFTP(h.Protocol) {
		d.ftpHostView(c, h)
		return
	}
	ui.Row(c).Grow(1).FillWidth().FillHeight().Children(func() {
		if d.sidePanel != "" && hostproto.IsSSH(h.Protocol) {
			d.dockedTerminalWorkspace(c, h, func() {
				ui.Column(c).FillHeight().Padding(0, 10, 10, 10).Children(func() {
					d.terminalTab(c, h)
				})
			})
		} else {
			ui.Column(c).Grow(1).FillHeight().Padding(0, 10, 10, 10).Children(func() {
				d.terminalTab(c, h)
			})
			d.hostRail(c, h)
		}
	})
}

// dockedTerminalWorkspace is the right-hand dock shared by host and local
// terminals. The terminal is the first Split pane and the SFTP/stats drawer is
// the second; the divider is a real, draggable boundary. This is deliberately
// not an overlay: the drawer takes its own column, the terminal keeps its left
// origin and gives up columns on the right, exactly like Motty's file dock.
func (d *desk) dockedTerminalWorkspace(c *ui.Context, h HostSummary, terminal func()) {
	if d.sidePanelWidth < minRightPanelWidth {
		d.sidePanelWidth = defaultRightPanelW
	}
	if d.sidePanelWidth > maxRightPanelWidth {
		d.sidePanelWidth = maxRightPanelWidth
	}
	ui.Split(c, &d.sidePanelWidth, terminal, func() {
		d.sidePanelView(c, h)
	}).SplitSecond().SplitGap(0).SplitReset(defaultRightPanelW).
		SplitLimits(ui.SplitLimits{
			FirstMin:  terminalMinWidth,
			SecondMin: minRightPanelWidth,
			SecondMax: maxRightPanelWidth,
		}).Grow(1).FillHeight()
	d.hostRail(c, h)
}

func (d *desk) termForSession(session string) *termState {
	if ts := d.terms[session]; ts != nil {
		return ts
	}
	ts := newTermState(normalizeTerminalScrollback(d.settings.TerminalScrollback))
	d.terms[session] = ts
	d.bindTerm(ts)
	return ts
}

// termFor accepts either a host id or a session key. A host resolves to the
// session the user is looking at, so command sending follows the active tab
// when one host has several terminal tabs.
func (d *desk) termFor(id string) *termState {
	if ts := d.terms[id]; ts != nil {
		return ts
	}
	if _, ok := d.host(id); ok {
		session := d.sessionForHost(id)
		if session != id {
			return d.termForSession(session)
		}
	}
	return d.termForSession(id)
}

func (d *desk) sessionHost(session string) string {
	if _, ok := d.host(session); ok {
		return session
	}
	for i := range d.tabs {
		if d.tabs[i].Kind == "host" && tabSession(d.tabs[i]) == session {
			return d.tabs[i].HostID
		}
	}
	return ""
}

func (d *desk) hostConnected(hostID string) bool {
	if d.status[hostID] == "connected" {
		return true
	}
	for session, ts := range d.terms {
		if d.sessionHost(session) == hostID && ts != nil && ts.shellWriter() != nil {
			return true
		}
	}
	return false
}

func (d *desk) hostHasLiveTerm(hostID string) bool {
	for session, ts := range d.terms {
		if d.sessionHost(session) != hostID || ts == nil {
			continue
		}
		if ts.connecting.Load() || ts.shellWriter() != nil {
			return true
		}
	}
	return false
}

func (d *desk) currentHostTerm() *termState {
	session := d.sessionForHost(d.current)
	d.currentSession = session
	return d.termForSession(session)
}

var (
	terminalSurface  = ui.RGB(12, 10, 16)
	terminalInk      = ui.Hex("#F2EEF5")
	terminalMuted    = ui.Hex("#A69FAD")
	terminalAccent   = ui.Hex("#D3BDEB")
	terminalError    = ui.Hex("#FF9A90")
	searchBg         = ui.RGBA(255, 209, 102, 0.28)
	searchSelectedBg = ui.RGBA(255, 209, 102, 0.55)
	searchSelectedFg = ui.Hex("#1C1620")
)

func (d *desk) terminalTab(c *ui.Context, h HostSummary) {
	t := c.Theme()
	ts := d.currentHostTerm()
	screenText := strings.TrimSpace(ts.emu.String())
	connected := ts.shellWriter() != nil

	d.termSearchBar(c, ts)
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Column(c).Fill().Padding(2).Gap(0).Radius(16).Background(terminalSurface).
			Border(1, t.Border).Clip().Label(L("终端区域")).Children(func() {
			switch {
			case ts.err != "":
				ui.Column(c).Grow(1).Padding(28).Gap(10).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Row(c).Size(44, 44).Radius(22).Background(terminalError.Alpha(0.12)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Icon(c, iconAlert).Size(24, 24).TextColor(terminalError)
					})
					ui.Text(c, L("连接失败")).FontSize(14).Bold().TextColor(terminalInk)
					ui.Text(c, ts.err).FontSize(12).TextColor(terminalError).TextAlign(ui.Center).Selectable()
					ui.Row(c).Gap(8).Children(func() {
						if primaryIconButton(c, iconPlug, L("重试")).Clicked() {
							d.openTerminal(h.ID)
						}
						if hostproto.ProtocolOf(h) == ProtocolSSH && isAuthError(ts.err) {
							if ui.Button(c, L("输入密码重试")).Clicked() {
								d.openAuthPrompt(h.ID, ts.err)
							}
						}
						if strings.Contains(ts.err, L("主机密钥")) {
							if ui.Button(c, L("信任新指纹")).Clicked() {
								d.trustHost(h.ID)
								d.reloadHosts()
								ts.err = ""
								d.openTerminal(h.ID)
							}
						}
						if ui.Button(c, L("编辑主机")).Clicked() {
							d.editHost(h)
						}
						if hostproto.ProtocolOf(h) == ProtocolSSH {
							if ui.Button(c, L("凭据库")).Clicked() {
								d.openSettings()
							}
						}
					})
				})
			case ts.connecting.Load():
				ui.Column(c).Grow(1).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					if hostproto.ProtocolOf(h) == ProtocolSSH {
						ui.Text(c, L("正在建立 SSH 终端…")).FontSize(13).Bold().TextColor(terminalInk)
						ui.Text(c, L("使用所选凭据或主机保存的密码/密钥自动登录")).FontSize(11).TextColor(terminalMuted)
					} else {
						ui.Text(c, fmt.Sprintf(L("正在建立 %s 终端…"), hostproto.Label(h.Protocol))).FontSize(13).Bold().TextColor(terminalInk)
						ui.Text(c, ternary(hostproto.ProtocolOf(h) == ProtocolSerial, L("串口数据会直接显示在终端中"), L("远端登录提示会直接显示在终端中"))).FontSize(11).TextColor(terminalMuted)
					}
					ui.Spinner(c).TextColor(terminalAccent)
				})
			case !connected && screenText == "":
				ui.Column(c).Grow(1).Padding(20).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Row(c).Size(42, 42).Radius(21).Background(terminalAccent.Alpha(0.12)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Icon(c, iconTerminal).Size(21, 21).TextColor(terminalAccent)
					})
					ui.Text(c, L("打开交互式终端")).FontSize(13).Bold().TextColor(terminalInk)
					ui.Text(c, L("连接后终端会自动获得焦点，可直接输入")).FontSize(11).TextColor(terminalMuted)
					if primaryIconButton(c, iconPlug, L("连接主机")).Clicked() {
						d.openTerminal(h.ID)
					}
				})
			default:
				canvas := d.terminalCanvas(c, h.ID, d.currentSession, ts, true)
				if connected && ts.wantFocus {
					canvas.Focus()
					ts.wantFocus = false
				}
			}

			d.commandDock(c, h.ID)
		})
	})
}

func (d *desk) detailsTab(c *ui.Context, h HostSummary) {
	t := c.Theme()
	st := d.status[h.ID]
	info := d.connInfo[h.ID]
	if ts := d.terms[d.sessionForHost(h.ID)]; ts != nil && ts.connInfo.Ok {
		info = ts.connInfo
	}
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Gap(12).Children(func() {
			ui.Row(c).Gap(12).Children(func() {
				ui.Column(c).Grow(1).Children(func() {
					card(c, func() {
						sectionTitle(c, L("连接"), hostProtocolLine(h))
						d.detailRow(c, L("协议"), hostproto.Label(h.Protocol), t.Text)
						d.detailRow(c, L("状态"), statusText(st), statusColor(c, st))
						if hostproto.ProtocolOf(h) == ProtocolSSH {
							d.detailRow(c, L("认证"), h.AuthLabel, t.Text)
							if h.CertificatePath != "" {
								d.detailRow(c, L("SSH 证书"), h.CertificatePath, t.Text)
							}
							if h.ProxyJump != "" {
								d.detailRow(c, L("跳板机"), h.ProxyJump, t.Text)
							}
							d.detailRow(c, L("用户名"), valueOr(h.Username, L("使用默认用户名")), t.Text)
						} else if hostproto.ProtocolOf(h) == ProtocolSerial {
							d.detailRow(c, L("串口设备"), valueOr(h.SerialPort, L("未配置")), t.Text)
							d.detailRow(c, L("串口参数"), hostproto.SerialSettingsLine(h), t.Text)
						} else {
							d.detailRow(c, L("主机地址"), h.Address, t.Text)
							d.detailRow(c, L("端口"), itoa(h.Port), t.Text)
						}
						if info.ServerVersion != "" && hostproto.ProtocolOf(h) == ProtocolSSH {
							d.detailRow(c, L("服务器"), info.ServerVersion, t.Text)
						}
						if info.LatencyMs > 0 {
							d.detailRow(c, L("握手延迟"), fmt.Sprintf("%d ms", info.LatencyMs), t.Text)
						}
						ui.Row(c).Gap(8).Children(func() {
							if st == "connected" {
								if ui.Button(c, L("断开连接")).Clicked() {
									d.disconnectHost(h.ID)
								}
							} else {
								if primaryIconButton(c, iconPlug, L("连接")).Clicked() {
									d.openTerminal(h.ID)
								}
							}
						})
					})
				})
				ui.Column(c).Grow(1).Children(func() {
					if hostproto.ProtocolOf(h) == ProtocolSSH {
						card(c, func() {
							sectionTitle(c, L("登录身份"), L("可选用一个凭据，也可使用主机自己的用户名、密码或私钥"))
							if h.CredentialID != "" {
								d.detailRow(c, L("凭据"), valueOr(h.CredentialName, L("已失效的凭据")), t.Text)
								d.detailRow(c, L("用户名"), valueOr(h.Username, L("未配置")), t.Text)
								d.detailRow(c, L("认证"), h.AuthLabel, t.Text)
							} else {
								d.detailRow(c, L("模式"), authModeLabel(h.AuthMode), t.Text)
								d.detailRow(c, L("私钥"), valueOr(h.KeyPath, L("使用默认私钥（若已配置）")), t.Text)
								d.detailRow(c, L("密钥口令"), boolText(h.HasKeyPassphrase, L("已保存"), L("未单独保存")), t.Text)
								d.detailRow(c, L("密码"), boolText(h.HasPassword, L("已保存"), boolText(h.UsesDefault, L("使用默认凭据"), L("未保存"))), t.Text)
							}
							if h.Username == "root" {
								d.detailRow(c, L("root 执行"), L("登录用户就是 root，直接执行"), t.Text)
							} else {
								d.detailRow(c, L("root 执行"), L("普通用户登录后 su 提权"), t.Text)
								d.detailRow(c, L("root 执行密码"), boolText(h.HasRootPassword, L("已保存"), L("未保存")), t.Text)
							}
							ui.Row(c).Children(func() {
								if ui.Button(c, L("编辑认证")).Clicked() {
									d.editHost(h)
								}
							})
						})
					} else {
						card(c, func() {
							sectionTitle(c, L("协议说明"), hostproto.Label(h.Protocol))
							if hostproto.ProtocolOf(h) == ProtocolSerial {
								ui.Text(c, L("串口终端直接读写本机串口设备，不支持 SFTP、主机概况、批量执行或编排任务。")).FontSize(11).TextColor(t.TextMuted)
								d.detailRow(c, L("数据位"), itoa(h.SerialDataBits), t.Text)
								d.detailRow(c, L("停止位"), itoa(h.SerialStopBits), t.Text)
								d.detailRow(c, L("校验"), hostproto.SerialParityLabel(h.SerialParity), t.Text)
								d.detailRow(c, L("流控"), hostproto.SerialFlowLabel(h.SerialFlow), t.Text)
							} else {
								ui.Text(c, L("Telnet 是明文协议，不校验服务器证书；登录提示与用户名、密码都在终端中交互。")).FontSize(11).TextColor(t.TextMuted)
							}
							ui.Row(c).Children(func() {
								if ui.Button(c, L("编辑主机")).Clicked() {
									d.editHost(h)
								}
							})
						})
					}
				})
			})

			if hostproto.ProtocolOf(h) == ProtocolSSH {
				card(c, func() {
					desc := L("首次连接需确认主机指纹；确认后可保存或仅本次登录，之后指纹变化会阻止登录")
					empty := L("尚未记录，首次连接确认后可保存")
					if h.AutoTrustHostKey {
						desc = L("导入时已选择信任：首次连接会自动保存指纹；之后指纹变化仍会阻止登录")
						empty = L("尚未记录，首次连接将自动信任并保存")
					}
					sectionTitle(c, L("主机密钥"), desc)
					ui.Text(c, valueOr(h.Fingerprint, empty)).Font("monospace").
						FontSize(11).TextColor(t.TextMuted).Selectable()
					ui.Row(c).Gap(8).Children(func() {
						if h.Fingerprint != "" {
							if ui.Button(c, L("信任新指纹")).Clicked() {
								d.trustHost(h.ID)
							}
						}
						if ui.Button(c, L("编辑主机")).Clicked() {
							d.editHost(h)
						}
					})
				})
			}

			card(c, func() {
				sectionTitle(c, L("危险操作"), L("删除主机不会删除凭据库中的凭据"))
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, L("从 Fletra 移除这台主机及其单独保存的密码与口令。")).FontSize(11).TextColor(t.TextMuted).Grow(1)
					if ui.Button(c, L("删除主机")).Clicked() {
						d.confirmDeleteHost(h)
					}
				})
			})
		})
	})
}

func boolText(v bool, yes, no string) string {
	if v {
		return yes
	}
	return no
}

func (d *desk) detailRow(c *ui.Context, label, value string, color ui.Color) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).Width(84)
		ui.Text(c, value).FontSize(12).TextColor(color).Grow(1).SingleLine()
	})
}

func (d *desk) connectHost(id string) {
	d.openTerminal(id)
}

func (d *desk) disconnectHost(id string) {
	d.forceDisconnectHostFully(id)
	d.update(func() {
		d.toast(L("已断开连接"))
	})
}

// forceDisconnectHost invalidates the current terminal attempt and returns
// without waiting for the network. The hub closes sockets in the background.
func (d *desk) forceDisconnectHost(id string) {
	agentHost := false
	if h, ok := d.host(id); ok && hostproto.IsAgent(h.Protocol) {
		agentHost = true
	}
	for session, ts := range d.terms {
		if ts == nil || d.sessionHost(session) != id {
			continue
		}
		if sh, ok := ts.shellWriter().(interface{ Close() }); ok {
			sh.Close()
		}
		if ts.connKey != "" {
			d.app.Hub.ForceDisconnectKey(ts.connKey)
		}
		ts.invalidateAttempt()
		ts.connecting.Store(false)
		ts.clearShell()
		ts.connInfo = ConnectResult{}
	}
	if agentHost {
		d.app.Agents.CloseTerminal(id)
	}
	d.status[id] = ""
	delete(d.connInfo, id)
}

// forceDisconnectHostFully also closes the host's default pooled connection,
// used when the user removes a host or explicitly disconnects everything.
func (d *desk) forceDisconnectHostFully(id string) {
	d.forceDisconnectHost(id)
	d.app.Hub.ForceDisconnect(id)
}

func (d *desk) reconnectHost(id string) {
	h, ok := d.host(id)
	if !ok {
		return
	}
	if hostproto.IsFTP(h.Protocol) {
		d.loadFiles(id, d.filesDir)
		return
	}
	if tab := d.currentHostTab(); tab != nil && tab.HostID == id {
		d.reconnectTab(*tab)
		return
	}
	d.ensureHostTab(id)
	d.openTerminal(id)
}

func (d *desk) trustHost(id string) {
	if err := d.app.Hub.TrustHost(id); err != nil {
		d.toastErr(err.Error())
		return
	}
	d.status[id] = ""
	d.toast(L("已清除旧指纹，下一次连接会重新信任"))
}

func sessionConnKey(hostID, session string) string {
	return hostID + "\x00session:" + session
}

func (d *desk) openTerminal(hostID string) {
	d.openTerminalInSession(hostID, d.sessionForHost(hostID))
}

// openTerminalInSession opens or focuses one specific terminal session of a
// host. Every session owns its own SSH transport and credentials as well as
// its PTY, emulator and scrollback; only the saved host identity is shared.
func (d *desk) openTerminalInSession(hostID, session string) {
	if h, ok := d.host(hostID); ok && hostproto.IsFTP(h.Protocol) {
		d.openHost(h.ID)
		return
	}
	host, _ := d.host(hostID)
	d.ensureHostTab(hostID)
	if tab := d.hostTabForSession(session); tab == nil {
		session = d.sessionForHost(hostID)
	}
	d.current = hostID
	d.currentSession = session
	ts := d.termForSession(session)
	ts.connKey = sessionConnKey(hostID, session)
	ts.wantFocus = true
	if ts.shellWriter() != nil {
		d.showHostSession(hostID, session)
		return
	}
	if ts.connecting.Load() {
		d.showHostSession(hostID, session)
		return
	}
	wasLive := d.hostHasLiveTerm(hostID)
	ts.connecting.Store(true)
	ts.err = ""
	ts.reset()
	d.showHostSession(hostID, session)
	if !wasLive {
		d.status[hostID] = "connecting"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	attempt := ts.startAttempt(cancel)
	ts.attemptSettled.Store(false)
	go func() {
		defer d.recoverBackground("ui_host")
		defer cancel()
		// A panic must not leave the tab in "connecting" forever, which would
		// also block every later reconnect for this session.
		defer func() {
			if ts.currentAttempt(attempt) {
				ts.connecting.Store(false)
				ts.attemptSettled.Store(true)
			}
		}()
		sh, err := d.openTerminalSession(ctx, hostID, ts.connKey, host)
		if err != nil {
			d.update(func() {
				defer ts.attemptSettled.Store(true)
				if !ts.currentAttempt(attempt) {
					return
				}
				ts.clearAttemptCancel()
				ts.connecting.Store(false)
				ts.err = err.Error()
				if d.hostHasLiveTerm(hostID) {
					d.status[hostID] = "connected"
				} else {
					d.status[hostID] = "error"
				}
			})
			return
		}
		if sh == nil {
			d.update(func() {
				defer ts.attemptSettled.Store(true)
				if !ts.currentAttempt(attempt) {
					return
				}
				ts.clearAttemptCancel()
				ts.connecting.Store(false)
				ts.err = L("终端会话为空")
				if d.hostHasLiveTerm(hostID) {
					d.status[hostID] = "connected"
				} else {
					d.status[hostID] = "error"
				}
			})
			return
		}
		if !ts.currentAttempt(attempt) {
			sh.Close()
			return
		}
		backlog := sh.AttachOutput(func(data []byte) {
			if len(data) == 0 || !ts.currentAttempt(attempt) {
				return
			}
			data = ts.maskTerminalOutput(data)
			ts.trackTerminalOutput(data)
			if len(data) == 0 || !ts.accept(data) {
				return
			}
			d.update(func() {
				if !ts.currentAttempt(attempt) {
					return
				}
				if ts.emu != nil {
					ts.feed(data)
				}
			})
		})
		sh.SetClosed(func(reason string) {
			d.update(func() {
				if !ts.currentAttempt(attempt) {
					return
				}
				ts.clearShell()
				ts.connecting.Store(false)
				ts.connInfo = ConnectResult{}
				d.app.Hub.ForceDisconnectKey(ts.connKey)
				if d.hostHasLiveTerm(hostID) {
					d.status[hostID] = "connected"
				} else {
					d.status[hostID] = ""
					delete(d.connInfo, hostID)
				}
				if ts.emu != nil {
					if tail := ts.flushTerminalOutput(); len(tail) > 0 {
						ts.feed(tail)
					}
					ts.emu.WriteString(L("\r\n\x1b[38;5;203m[连接已结束] ") + reason + "\x1b[0m\r\n")
				}
			})
		})
		backlogBytes := backlog
		closed := sh.Closed()
		var connRes ConnectResult
		if h, ok := d.host(hostID); ok && hostproto.IsAgent(h.Protocol) {
			connRes = ConnectResult{Ok: true, Auth: "MQTT", AuthSource: "Agent"}
		} else if st := d.app.Hub.StatusKey(hostID, ts.connKey); st.Connected {
			connRes = ConnectResult{Ok: true, Auth: st.Auth, AuthSource: st.AuthSource, LatencyMs: st.LatencyMs, ServerVersion: st.ServerVersion}
		}
		d.update(func() {
			defer ts.attemptSettled.Store(true)
			if !ts.currentAttempt(attempt) {
				go sh.Close()
				return
			}
			ts.clearAttemptCancel()
			if ts.emu == nil {
				ts.emu = term.NewEmulator(termCols, termRows)
				ts.startReplies()
			}
			if len(backlogBytes) > 0 {
				ts.feed(backlogBytes)
			}
			if pending := ts.begin(); len(pending) > 0 {
				ts.feed(pending)
			}
			ts.connecting.Store(false)
			if !closed {
				ts.setShell(sh)
				ts.startReplies()
				d.status[hostID] = "connected"
				ts.connInfo = connRes
				if connRes.Ok && d.current == hostID && d.currentSession == session {
					d.connInfo[hostID] = connRes
				}
				d.runLoginBlock(hostID, ts, sh)
			}
		})
	}()
}

// openTerminalSession runs on a background goroutine. The caller resolves the
// host on the UI thread and passes agentHost here, because d.hosts is replaced
// by reloadHosts on the UI thread and must not be read concurrently.
func (d *desk) openTerminalSession(ctx context.Context, hostID, connKey string, h HostSummary) (TerminalSession, error) {
	if h.ID == "" {
		return nil, errors.New(L("主机不存在"))
	}
	if hostproto.IsAgent(h.Protocol) {
		return d.app.Agents.OpenCommandTerminal(h.AgentID, hostID)
	}
	info, err := d.app.Hub.OpenTerminalKey(ctx, hostID, connKey, termCols, termRows)
	if err != nil {
		return nil, err
	}
	return d.app.Hub.Terminal(info.ShellID)
}

func hostSummaryOr(d *desk, id string) HostSummary {
	if h, ok := d.host(id); ok {
		return h
	}
	return HostSummary{ID: id, Name: id}
}

// hostModalView edits a host. The password fields start empty on purpose:
// the vault never reveals a stored secret to the interface.
func (d *desk) hostModalView(c *ui.Context) {
	if !d.hostModal {
		return
	}
	t := c.Theme()
	if d.hostForm.Protocol == ProtocolAgent {
		d.agentHostModalView(c)
		return
	}
	modalCard(c, modalOptions{
		Open:     &d.hostModal,
		Width:    580,
		Title:    ternary(d.hostForm.ID == "", L("新建主机"), L("编辑主机")),
		Subtitle: L("选择连接协议；SSH 可使用凭据库，Telnet 与串口使用终端，FTP 仅提供文件管理。"),
	}, func() {
		c.OnWindowShortcut(ui.Cmd, ui.KeyS, func() { d.saveHost() })
		_, viewportH := c.Size()
		scrollH := viewportH - 300
		if scrollH < 340 {
			scrollH = 340
		}
		if scrollH > 560 {
			scrollH = 560
		}
		ui.Scroll(c).Height(scrollH).Children(func() {
			ui.Column(c).Gap(12).Children(func() {
				ui.Row(c).Gap(10).Children(func() {
					ui.Field(c, L("名称"), func() {
						ui.TextInput(c, &d.hostForm.Name).Height(34).Placeholder(L("生产 Web 服务器")).Label(L("名称"))
					}).Grow(1)
					ui.Field(c, L("分组"), func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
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
							if ui.Select(c, &opt, opts).Label(L("分组")).Grow(1).Changed() {
								if opt == ungrouped {
									d.hostForm.Group = ""
								} else {
									d.hostForm.Group = opt
								}
							}
							if ui.Button(c, L("新建")).Clicked() {
								d.promptNewGroup(func(name string) { d.hostForm.Group = name })
							}
						})
					}).Grow(1)
				})
				protocolOpt := hostproto.Label(d.hostForm.Protocol)
				ui.Field(c, L("协议"), func() {
					if ui.Select(c, &protocolOpt, []string{"SSH", "Telnet", L("串口"), "FTP"}).Label(L("协议")).Changed() {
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
					}
				}).Description(d.protocolDescription())
				if d.hostForm.Protocol == ProtocolSSH {
					ui.Field(c, L("登录凭据"), func() {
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
						if ui.Select(c, &choice, opts).Label(L("登录凭据")).Changed() {
							for i, name := range opts {
								if name == choice {
									d.hostForm.CredentialID = ids[i]
									break
								}
							}
						}
					}).Description(L("选择凭据后，登录用户名、密码和私钥都使用该凭据；下面的主机字段不会生效。"))
					if d.hostForm.CredentialID != "" {
						if cv := d.credentialByID(d.hostForm.CredentialID); cv != nil {
							ui.Row(c).Gap(10).AlignItems(ui.Center).Padding(12, 10, 12, 10).
								Background(t.SurfaceHover).Radius(9).Children(func() {
								ui.Icon(c, iconKey).Size(16, 16).TextColor(t.Accent)
								ui.Column(c).Gap(2).Grow(1).Children(func() {
									ui.Text(c, cv.Name).FontSize(12).Bold()
									ui.Text(c, credentialSummaryText(*cv)).FontSize(10).TextColor(t.TextMuted)
								})
								if ui.Button(c, L("管理凭据")).Clicked() {
									d.hostModal = false
									d.openSettings()
								}
							})
						} else {
							ui.Text(c, L("所选凭据已被删除，请重新选择。")).FontSize(11).TextColor(t.Danger)
						}
					}
					ui.Row(c).Gap(10).AlignItems(ui.End).Children(func() {
						ui.Field(c, L("主机地址"), func() {
							ui.TextInput(c, &d.hostForm.Address).Height(34).Placeholder(L("10.0.0.12 或 example.com")).Label(L("主机地址"))
						}).Grow(1)
						ui.Field(c, L("端口"), func() {
							ui.TextInput(c, &d.hostForm.Port).Height(34).Placeholder("22").Label(L("端口")).Width(90)
						})
					})
					if d.hostForm.CredentialID == "" {
						ui.Field(c, L("登录用户"), func() {
							ui.TextInput(c, &d.hostForm.Username).Height(34).Placeholder(L("例如 deploy；填 root 则直接以 root 登录")).Label(L("登录用户"))
						}).Description(L("用户名就是执行身份：root 直接以 root 执行，不需要 root 密码；普通用户由编排选择 root 执行时用下面的密码 su 提权。"))
						authOpt := authModeLabel(d.hostForm.AuthMode)
						ui.Field(c, L("认证方式"), func() {
							if ui.Select(c, &authOpt, []string{L("自动（已配置凭据）"), L("仅密码"), L("仅密钥")}).Label(L("认证方式")).Changed() {
								d.hostForm.AuthMode = authModeFromLabel(authOpt)
							}
						}).Description(L("自动模式只使用已配置的私钥和密码，不会探测系统默认身份。"))

						ui.Field(c, L("私钥文件"), func() {
							ui.Row(c).Gap(8).Children(func() {
								ui.TextInput(c, &d.hostForm.KeyPath).Height(34).Placeholder(L("留空使用默认凭据中的私钥")).Label(L("私钥文件")).Grow(1)
								if ui.Button(c, L("浏览…")).Clicked() {
									d.pickKey(&d.hostForm.KeyPath)
								}
							})
						})
						ui.Field(c, L("SSH 证书（可选）"), func() {
							ui.Row(c).Gap(8).Children(func() {
								ui.TextInput(c, &d.hostForm.CertificatePath).Height(34).Placeholder(L("留空自动查找 <私钥>-cert.pub")).Label(L("SSH 证书")).Grow(1)
								if ui.Button(c, L("浏览…")).Clicked() {
									d.pickCertificate(&d.hostForm.CertificatePath)
								}
							})
						}).Description(L("用于 CA 签发的 OpenSSH 证书；留空时自动读取私钥同目录的 -cert.pub。"))

						ui.Field(c, L("密码"), func() {
							ui.Row(c).Gap(8).Children(func() {
								pw := ui.TextInput(c, &d.hostForm.Password).Height(34).
									Placeholder(d.passwordPlaceholder()).Label(L("密码")).Grow(1)
								if !d.hostForm.ShowPassword {
									pw.Password()
								}
								ui.Checkbox(c, &d.hostForm.ShowPassword, L("显示"))
							})
						}).Description(L("留空表示保持不变；新主机留空则使用默认密码。"))
						if d.hostForm.ID != "" {
							ui.Checkbox(c, &d.hostForm.ClearPassword, L("清除这台主机已保存的密码"))
						}

						ui.Field(c, L("密钥口令"), func() {
							ui.TextInput(c, &d.hostForm.Passphrase).Height(34).Password().
								Placeholder(L("如私钥有口令，可在此填写")).Label(L("密钥口令"))
						})
						if d.hostForm.ID != "" {
							ui.Checkbox(c, &d.hostForm.ClearPassphrase, L("清除这台主机已保存的密钥口令"))
						}

					}
					ui.Field(c, L("跳板机（可选）"), func() {
						ui.TextInput(c, &d.hostForm.ProxyJump).Height(34).Placeholder(L("主机别名，或 user@bastion:22")).Label(L("跳板机"))
					}).Description(L("通过跳板机建立 SSH 连接；可填已导入的主机别名或 user@host:port。"))

					ui.Row(c).Gap(10).AlignItems(ui.End).Children(func() {
						ui.Field(c, L("保活间隔（秒）"), func() {
							ui.TextInput(c, &d.hostForm.KeepAliveInterval).Height(34).Placeholder("30").Label(L("保活间隔（秒）"))
						}).Width(170)
						ui.Field(c, L("保活失败次数"), func() {
							ui.TextInput(c, &d.hostForm.KeepAliveCountMax).Height(34).Placeholder("3").Label(L("保活失败次数"))
						}).Width(150)
					}).Description(L("每隔指定秒数发送一次 SSH 保活请求；连续失败达到设定次数后断开。填 0 关闭保活。"))

					ui.Field(c, L("登录后执行代码块"), func() {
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
						if ui.Select(c, &choice, opts).Label(L("登录后执行代码块")).Changed() {
							for i, name := range opts {
								if name == choice {
									d.hostForm.LoginBlockID = ids[i]
									break
								}
							}
						}
					}).Description(L("SSH 终端登录成功后自动执行一次，与手动点击代码块使用同一套解析和发送逻辑；只写入当前会话，不广播，失败会显示在终端和状态栏。"))

					ui.Field(c, L("root 执行密码（编排 su 用）"), func() {
						pw := ui.TextInput(c, &d.hostForm.RootPassword).Height(34).
							Placeholder(ternary(d.hostForm.ID == "", L("输入 root 密码"), L("已保存的 root 密码不会显示；留空表示不修改"))).
							Label(L("root 执行密码"))
						if !d.hostForm.ShowRootPassword {
							pw.Password()
						}
						ui.Checkbox(c, &d.hostForm.ShowRootPassword, L("显示"))
					}).Description(L("只在编排选择 root 执行、且登录用户不是 root 时通过 su 使用；终端不用这个密码。登录用户填 root 时无需填写。"))
					if d.hostForm.ID != "" {
						ui.Checkbox(c, &d.hostForm.ClearRootPassword, L("清除这台主机已保存的 root 执行密码"))
					}

				} else if d.hostForm.Protocol == ProtocolFTP {
					ui.Row(c).Gap(10).AlignItems(ui.End).Children(func() {
						ui.Field(c, L("主机地址"), func() {
							ui.TextInput(c, &d.hostForm.Address).Height(34).Placeholder(L("10.0.0.12 或 ftp.example.com")).Label(L("主机地址"))
						}).Grow(1)
						ui.Field(c, L("端口"), func() {
							ui.TextInput(c, &d.hostForm.Port).Height(34).Placeholder("21").Label(L("端口")).Width(90)
						})
					})
					ui.Field(c, L("用户名"), func() {
						ui.TextInput(c, &d.hostForm.Username).Height(34).Placeholder(L("留空为匿名登录")).Label(L("用户名"))
					})
					ui.Field(c, L("密码"), func() {
						ui.Row(c).Gap(8).Children(func() {
							pw := ui.TextInput(c, &d.hostForm.Password).Height(34).
								Placeholder(d.passwordPlaceholder()).Label(L("密码")).Grow(1)
							if !d.hostForm.ShowPassword {
								pw.Password()
							}
							ui.Checkbox(c, &d.hostForm.ShowPassword, L("显示"))
						})
					})
					if d.hostForm.ID != "" {
						ui.Checkbox(c, &d.hostForm.ClearPassword, L("清除这台主机已保存的密码"))
					}
					ui.Checkbox(c, &d.hostForm.FTPS, L("使用 FTPS（显式 TLS）"))
					ui.Text(c, L("连接后发送 AUTH TLS 并校验证书；服务器需支持显式 FTPS。")).FontSize(11).TextColor(t.TextMuted)
				} else if d.hostForm.Protocol == ProtocolTelnet {
					ui.Row(c).Gap(10).AlignItems(ui.End).Children(func() {
						ui.Field(c, L("主机地址"), func() {
							ui.TextInput(c, &d.hostForm.Address).Height(34).Placeholder(L("10.0.0.12 或 example.com")).Label(L("主机地址"))
						}).Grow(1)
						ui.Field(c, L("端口"), func() {
							ui.TextInput(c, &d.hostForm.Port).Height(34).Placeholder("23").Label(L("端口")).Width(90)
						})
					})
					ui.Text(c, L("Telnet 不加密传输，也不支持主机密钥校验。登录用户名和密码由远端提示，在终端中输入。")).
						FontSize(11).TextColor(t.TextMuted)
				} else {
					ui.Field(c, L("串口设备"), func() {
						ui.Row(c).Gap(8).Children(func() {
							ui.TextInput(c, &d.hostForm.SerialPort).Height(34).Placeholder("COM3 或 /dev/ttyUSB0").Label(L("串口设备")).Grow(1)
							if ui.Button(c, L("扫描")).Clicked() {
								d.serialPorts = serialport.Candidates()
								if len(d.serialPorts) == 0 {
									d.toastErr(L("未检测到串口设备，请手动填写设备路径"))
								}
							}
						})
					}).Description(L("Windows 常见 COM1–COM256；Linux 常见 /dev/ttyUSB*、/dev/ttyACM*；macOS 常见 /dev/cu.*。"))
					if len(d.serialPorts) > 0 {
						ui.Field(c, L("检测到的串口"), func() {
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
							if ui.Select(c, &opt, opts).Label(L("检测到的串口")).Changed() {
								d.hostForm.SerialPort = opt
							}
						})
					}
					ui.Row(c).Gap(10).Children(func() {
						ui.Field(c, L("波特率"), func() {
							ui.Select(c, &d.hostForm.SerialBaud, []string{"1200", "2400", "4800", "9600", "19200", "38400", "57600", "115200", "230400"}).Label(L("波特率"))
						}).Grow(1)
						ui.Field(c, L("数据位"), func() {
							ui.Select(c, &d.hostForm.SerialDataBits, []string{"5", "6", "7", "8"}).Label(L("数据位"))
						}).Grow(1)
						ui.Field(c, L("停止位"), func() {
							ui.Select(c, &d.hostForm.SerialStopBits, []string{"1", "2"}).Label(L("停止位"))
						}).Grow(1)
					})
					ui.Row(c).Gap(10).Children(func() {
						parityOpt := hostproto.SerialParityLabel(d.hostForm.SerialParity)
						ui.Field(c, L("校验位"), func() {
							if ui.Select(c, &parityOpt, []string{L("无校验"), L("奇校验"), L("偶校验")}).Label(L("校验位")).Changed() {
								d.hostForm.SerialParity = hostproto.SerialParityValue(parityOpt)
							}
						}).Grow(1)
						flowOpt := hostproto.SerialFlowLabel(d.hostForm.SerialFlow)
						ui.Field(c, L("流控"), func() {
							if ui.Select(c, &flowOpt, []string{L("无流控"), L("硬件 RTS/CTS"), L("软件 XON/XOFF")}).Label(L("流控")).Changed() {
								d.hostForm.SerialFlow = hostproto.SerialFlowValue(flowOpt)
							}
						}).Grow(1)
					})
				}
				if d.hostForm.Err != "" {
					ui.Text(c, d.hostForm.Err).FontSize(11).TextColor(t.Danger)
				}
			})
		})

	}, func() {
		ui.Text(c, L("上下滚动查看完整设置")).FontSize(10).TextColor(t.TextMuted).Grow(1)
		modalCancelButton(c, func() { d.hostModal = false })
		if ui.PrimaryButton(c, ternary(d.hostForm.ID == "", L("添加主机"), L("保存修改"))).Clicked() {
			d.saveHost()
		}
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
	d.hostModal = true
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
		ID:                h.ID,
		Name:              h.Name,
		Group:             h.Group,
		Protocol:          protocol,
		AgentID:           h.AgentID,
		Address:           h.Address,
		Port:              ternary(protocol == ProtocolSerial, "", fmt.Sprintf("%d", port)),
		SerialPort:        h.SerialPort,
		SerialBaud:        fmt.Sprintf("%d", baud),
		SerialDataBits:    fmt.Sprintf("%d", bits),
		SerialStopBits:    fmt.Sprintf("%d", stop),
		SerialParity:      parity,
		SerialFlow:        flow,
		Username:          ternary(h.StoredUsername != "", h.StoredUsername, h.Username),
		CredentialID:      h.CredentialID,
		AuthMode:          h.AuthMode,
		KeyPath:           h.KeyPath,
		CertificatePath:   h.CertificatePath,
		ProxyJump:         h.ProxyJump,
		FTPS:              h.FTPS,
		KeepAliveInterval: keepAliveIntervalValue(h),
		KeepAliveCountMax: keepAliveCountValue(h),
		LoginBlockID:      h.LoginBlockID,
	}
	d.serialPorts = serialport.Candidates()
	d.hostModal = true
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

func (d *desk) saveHost() {
	f := &d.hostForm
	f.Err = ""
	protocol := hostproto.NormalizeProtocol(f.Protocol)
	if protocol == ProtocolAgent {
		if f.ID == "" {
			f.Err = L("Agent 由 MQTT 自动发现，不能手动新建")
			return
		}
		name := strings.TrimSpace(f.Name)
		if name == "" {
			f.Err = L("请填写名称")
			return
		}
		go func() {
			defer d.recoverBackground("ui_host")
			err := d.app.Agents.UpdateAgentMeta(f.ID, name, strings.TrimSpace(f.Group))
			d.update(func() {
				if err != nil {
					f.Err = err.Error()
					return
				}
				d.reloadHosts()
				d.hostModal = false
				d.toast(L("Agent 主机已保存"))
			})
		}()
		return
	}
	addr := strings.TrimSpace(f.Address)
	serialDevice := strings.TrimSpace(f.SerialPort)
	port := 0
	if protocol == ProtocolSerial {
		if serialDevice == "" {
			f.Err = L("请填写串口设备")
			return
		}
	} else {
		if addr == "" {
			f.Err = L("请填写主机地址")
			return
		}
		port = hostproto.DefaultPort(protocol)
		if strings.TrimSpace(f.Port) != "" {
			p, err := strconv.Atoi(strings.TrimSpace(f.Port))
			if err != nil || p < 1 || p > 65535 {
				f.Err = L("端口需在 1 到 65535 之间")
				return
			}
			port = p
		}
	}
	serialBaud, serialBits, serialStop := 115200, 8, 1
	if protocol == ProtocolSerial {
		var err error
		if serialBaud, err = strconv.Atoi(valueOr(strings.TrimSpace(f.SerialBaud), "115200")); err != nil {
			f.Err = L("不支持的串口波特率")
			return
		}
		if serialBits, err = strconv.Atoi(valueOr(strings.TrimSpace(f.SerialDataBits), "8")); err != nil {
			f.Err = L("串口数据位需为 5–8，停止位需为 1 或 2")
			return
		}
		if serialStop, err = strconv.Atoi(valueOr(strings.TrimSpace(f.SerialStopBits), "1")); err != nil {
			f.Err = L("串口数据位需为 5–8，停止位需为 1 或 2")
			return
		}
	}
	passwordChanged := f.Password != "" || f.ClearPassword
	passphraseChanged := f.Passphrase != "" || f.ClearPassphrase
	rootPasswordChanged := f.RootPassword != "" || f.ClearRootPassword
	keepAliveInterval := 30
	keepAliveDisabled := false
	keepAliveCountMax := 3
	if protocol == ProtocolSSH {
		if raw := strings.TrimSpace(f.KeepAliveInterval); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 || n > 86400 {
				f.Err = L("保活间隔需在 0 到 86400 秒之间")
				return
			}
			if n == 0 {
				keepAliveDisabled = true
			} else {
				keepAliveInterval = n
			}
		}
		if raw := strings.TrimSpace(f.KeepAliveCountMax); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 || n > 100 {
				f.Err = L("保活失败次数需在 1 到 100 之间")
				return
			}
			keepAliveCountMax = n
		}
	}
	if f.ClearPassword {
		f.Password = ""
	}
	if f.ClearPassphrase {
		f.Passphrase = ""
	}
	if f.ClearRootPassword {
		f.RootPassword = ""
	}
	in := HostInput{
		ID:                   f.ID,
		Name:                 strings.TrimSpace(f.Name),
		Protocol:             protocol,
		Address:              addr,
		Port:                 port,
		SerialPort:           serialDevice,
		SerialBaud:           serialBaud,
		SerialDataBits:       serialBits,
		SerialStopBits:       serialStop,
		SerialParity:         strings.ToLower(strings.TrimSpace(valueOr(f.SerialParity, SerialParityNone))),
		SerialFlow:           strings.ToLower(strings.TrimSpace(valueOr(f.SerialFlow, SerialFlowNone))),
		Username:             strings.TrimSpace(f.Username),
		CredentialID:         f.CredentialID,
		Group:                strings.TrimSpace(f.Group),
		AuthMode:             f.AuthMode,
		KeyPath:              strings.TrimSpace(f.KeyPath),
		CertificatePath:      strings.TrimSpace(f.CertificatePath),
		ProxyJump:            strings.TrimSpace(f.ProxyJump),
		FTPS:                 f.FTPS,
		KeepAliveInterval:    keepAliveInterval,
		KeepAliveCountMax:    keepAliveCountMax,
		KeepAliveDisabled:    keepAliveDisabled,
		LoginBlockID:         strings.TrimSpace(f.LoginBlockID),
		Password:             f.Password,
		PasswordChanged:      passwordChanged,
		RootPassword:         f.RootPassword,
		RootPasswordChanged:  rootPasswordChanged,
		KeyPassphrase:        f.Passphrase,
		KeyPassphraseChanged: passphraseChanged,
	}
	if protocol != ProtocolSSH {
		in.CredentialID = ""
		in.AuthMode = AuthAuto
		in.KeyPath = ""
		in.CertificatePath = ""
		in.ProxyJump = ""
		in.FTPS = false
		in.KeepAliveInterval = 0
		in.KeepAliveCountMax = 0
		in.KeepAliveDisabled = false
		in.LoginBlockID = ""
		in.RootPassword = ""
		in.RootPasswordChanged = false
		in.KeyPassphrase = ""
		in.KeyPassphraseChanged = false
		if protocol != ProtocolFTP {
			in.Username = ""
			in.Password = ""
			in.PasswordChanged = false
		}
	}
	if strings.TrimSpace(in.CredentialID) != "" {
		// The credential owns username, password and key material. Clear
		// stale host-level values so removing the credential later cannot
		// silently fall back to an old identity.
		in.Username = ""
		in.AuthMode = AuthAuto
		in.KeyPath = ""
		in.CertificatePath = ""
		in.Password = ""
		in.PasswordChanged = true
		in.KeyPassphrase = ""
		in.KeyPassphraseChanged = true
	}
	go func() {
		defer d.recoverBackground("ui_host")
		out, err := NewHosts(d.app).Save(in)
		d.update(func() {
			if err != nil {
				f.Err = err.Error()
				return
			}
			d.reloadHosts()
			if f.ID == "" {
				d.current = out.ID
			}
			d.hostModal = false
			d.toast(L("主机已保存"))
			if d.hostForm.ID != "" {
				d.screen = screenHost
				d.current = out.ID
			}
		})
	}()
}

func (d *desk) pickCertificate(target *string) {
	go func() {
		defer d.recoverBackground("ui_host")
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: d.win,
			Title:  L("选择 SSH 证书"),
			Filters: []mygo.FileFilter{
				{Name: L("OpenSSH 证书"), Extensions: []string{"pub", "*"}},
			},
			ShowHiddenFiles: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		d.update(func() { *target = paths[0] })
	}()
}

func (d *desk) pickKey(target *string) {
	go func() {
		defer d.recoverBackground("ui_host")
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: d.win,
			Title:  L("选择私钥文件"),
			Filters: []mygo.FileFilter{
				{Name: L("私钥"), Extensions: []string{"pem", "key", "ppk", "*"}},
			},
			ShowHiddenFiles: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		d.update(func() { *target = paths[0] })
	}()
}

func (d *desk) confirmDeleteHost(h HostSummary) {
	d.confirmDeleteHosts([]string{h.ID})
}

func (d *desk) confirmDeleteHosts(ids []string) {
	ids = uniqueNonEmptyIDs(ids)
	if len(ids) == 0 {
		return
	}
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		if h, ok := d.host(id); ok {
			names = append(names, h.Name)
		} else {
			names = append(names, id)
		}
	}
	if len(ids) == 1 {
		if h, ok := d.host(ids[0]); ok && hostproto.IsAgent(h.Protocol) {
			d.confirm = confirmState{
				Open:         true,
				Title:        L("隐藏 “") + h.Name + "”？",
				Message:      L("这台 Agent 会从主机列表隐藏并加入忽略列表，不再自动出现；可在 MQTT 设置中恢复。"),
				ConfirmLabel: L("隐藏"),
				Action: func() {
					go func() {
						defer d.recoverBackground("ui_host")
						d.update(func() {
							if err := d.deleteHostsNow(ids); err != nil {
								d.toastErr(err.Error())
								return
							}
							d.toast(L("Agent 已隐藏"))
						})
					}()
				},
			}
			return
		}
	}
	agentCount := 0
	for _, id := range ids {
		if h, ok := d.host(id); ok && hostproto.IsAgent(h.Protocol) {
			agentCount++
		}
	}
	if len(ids) > 1 && agentCount == len(ids) {
		d.confirm = confirmState{
			Open:         true,
			Title:        fmt.Sprintf(L("隐藏选中的 %d 台 Agent？"), len(ids)),
			Message:      L("这些 Agent 会从主机列表隐藏并加入忽略列表，不再自动出现；可在 MQTT 设置中恢复。"),
			ConfirmLabel: L("隐藏"),
			Action: func() {
				go func() {
					defer d.recoverBackground("ui_host")
					d.update(func() {
						if err := d.deleteHostsNow(ids); err != nil {
							d.toastErr(err.Error())
							return
						}
						d.toast(fmt.Sprintf(L("已隐藏 %d 台 Agent"), len(ids)))
					})
				}()
			},
		}
		return
	}
	title := L("删除 “") + names[0] + "”？"
	message := L("这台主机单独保存的密码与口令会一并删除，凭据库中的凭据不受影响。此操作无法撤销。")
	if len(ids) > 1 {
		preview := strings.Join(names, "、")
		if len([]rune(preview)) > 40 {
			preview = string([]rune(preview)[:40]) + "…"
		}
		title = fmt.Sprintf(L("删除选中的 %d 台主机？"), len(ids))
		message = fmt.Sprintf(L("将删除 %s。它们单独保存的密码与口令会一并删除，凭据库中的凭据不受影响。此操作无法撤销。"), preview)
	}
	d.confirm = confirmState{
		Open:    true,
		Danger:  true,
		Title:   title,
		Message: message,
		Action: func() {
			go func() {
				defer d.recoverBackground("ui_host")
				d.update(func() {
					err := d.deleteHostsNow(ids)
					if err != nil {
						d.toastErr(err.Error())
						return
					}
					if len(ids) == 1 {
						d.toast(L("主机已删除"))
					} else {
						d.toast(fmt.Sprintf(L("已删除 %d 台主机"), len(ids)))
					}
				})
			}()
		},
	}
}

// deleteHostsNow removes hosts and all UI state that points at them. The
// caller is responsible for wrapping it in d.update.
func (d *desk) deleteHostsNow(ids []string) error {
	ids = uniqueNonEmptyIDs(ids)
	if len(ids) == 0 {
		return nil
	}
	doomed := make(map[string]bool, len(ids))
	removed := 0
	errs := make([]string, 0, len(ids))
	for _, id := range ids {
		if err := NewHosts(d.app).Remove(id); err != nil {
			errs = append(errs, err.Error())
			continue
		}
		doomed[id] = true
		removed++
	}
	if removed == 0 {
		return fmt.Errorf("%s", strings.Join(errs, "；"))
	}
	activeDeleted := false
	active := d.activeTabID()
	for _, t := range append([]workTab(nil), d.tabs...) {
		if t.Kind != "host" || !doomed[t.HostID] {
			continue
		}
		if t.ID == active {
			activeDeleted = true
		}
		d.cleanupTab(t)
		d.removeTab(t.ID)
	}
	for id := range doomed {
		d.forceDisconnectHostFully(id)
		d.dropFilePanelsForHost(id)
		delete(d.terms, id)
		delete(d.status, id)
		delete(d.batch, id)
		d.selection.Remove(id)
	}
	if d.current != "" && doomed[d.current] {
		d.current = ""
		d.currentSession = ""
	}
	if activeDeleted || d.screen == screenHost && d.current == "" {
		d.goOverview()
	}
	d.reloadHosts()
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "；"))
	}
	return nil
}

func uniqueNonEmptyIDs(ids []string) []string {
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func dbgState(d *desk) string {
	return fmt.Sprintf("%s/%s", d.screen, d.current)
}

// hostTileDetail is the secondary host-list line for protocol tiles.
func hostTileDetail(h HostSummary) string {
	switch hostproto.ProtocolOf(h) {
	case ProtocolSerial:
		device := hostproto.SerialDeviceName(h.SerialPort)
		if device == "" {
			device = hostAddr(h)
		}
		return device + " · " + hostproto.SerialFrameLine(h)
	case ProtocolAgent:
		return "MQTT · " + hostAddr(h)
	default:
		return hostLogin(h)
	}
}

// sshOnlyIDs drops Telnet/serial hosts from actions that require SSH.
func (d *desk) sshOnlyIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if h, ok := d.host(id); ok && hostproto.IsSSH(h.Protocol) {
			out = append(out, id)
		}
	}
	return out
}
