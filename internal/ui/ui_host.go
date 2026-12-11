package ui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
	"github.com/wuhen8/fletra/internal/serialport"
	"github.com/wuhen8/fletra/internal/term"
)

func (d *desk) hostView() {
	h, ok := d.host(d.current)
	if !ok {
		d.screen = screenOverview
		d.overviewView()
		return
	}
	if hostproto.IsFTP(h.Protocol) {
		d.ftpHostView(h)
		return
	}
	ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if d.sidePanel != "" && hostproto.IsSSH(h.Protocol) {
			d.dockedTerminalWorkspace(h, func() {
				ui.Column().Style(s.Height(s.Fill), s.Padding(0, 10, 10, 10)).Children(func() {
					d.terminalTab(h)
				})
			})
		} else {
			ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Padding(0, 10, 10, 10)).Children(func() {
				d.terminalTab(h)
			})
			d.hostRail(h)
		}
	})
}

// dockedTerminalWorkspace is the right-hand dock shared by host and local
// terminals. The terminal is the first Split pane and the SFTP/stats drawer is
// the second; the divider is a real, draggable boundary. This is deliberately
// not an overlay: the drawer takes its own column, the terminal keeps its left
// origin and gives up columns on the right, exactly like Motty's file dock.
func (d *desk) dockedTerminalWorkspace(h HostSummary, terminal func()) {
	if d.sidePanelWidth < minRightPanelWidth {
		d.sidePanelWidth = defaultRightPanelW
	}
	if d.sidePanelWidth > maxRightPanelWidth {
		d.sidePanelWidth = maxRightPanelWidth
	}
	// TODO(mygo 1.0): ui.Split takes a signal in 1.0, not a pointer: keep d.sidePanelWidth in a *ui.Signal and pass it
	// TODO(mygo 1.0): SplitLimits is a split's .Limits in 1.0, called before Style
	// TODO(mygo 1.0): SplitReset is a split's .Reset in 1.0, called before Style
	// TODO(mygo 1.0): SplitGap is a split's .Gap in 1.0, called before Style
	// TODO(mygo 1.0): SplitSecond is a split's .Second in 1.0, called before Style
	ui.Split(bindF32(&d.sidePanelWidth), terminal, func() {
		d.sidePanelView(h)
	}).Second().Gap(0).Reset(defaultRightPanelW).
		Limits(ui.SplitLimits{
			FirstMin:  terminalMinWidth,
			SecondMin: minRightPanelWidth,
			SecondMax: maxRightPanelWidth,
		}).Style(s.Grow(1), s.Height(s.Fill))
	d.hostRail(h)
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
	terminalSurface  = s.RGB(12, 10, 16)
	terminalInk      = s.Hex("#F2EEF5")
	terminalMuted    = s.Hex("#A69FAD")
	terminalAccent   = s.Hex("#D3BDEB")
	terminalError    = s.Hex("#FF9A90")
	searchBg         = s.RGBA(255, 209, 102, 0.28)
	searchSelectedBg = s.RGBA(255, 209, 102, 0.55)
	searchSelectedFg = s.Hex("#1C1620")
)

func (d *desk) terminalTab(h HostSummary) {
	ts := d.currentHostTerm()
	screenText := strings.TrimSpace(ts.emu.String())
	connected := ts.shellWriter() != nil

	d.termSearchBar(ts)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(2), s.Gap(0), s.Radius(16), s.Background(terminalSurface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.Overflow(s.Clip)).Label(L("终端区域")).Children(func() {
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case ts.err != "":
				ui.Column().Style(s.Grow(1), s.Padding(28), s.Gap(10), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					// TODO(mygo 1.0): .Background(terminalError.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(44), s.Height(44), s.Radius(22), s.Background(terminalError.Alpha(0.12)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Icon(iconAlert).Style(s.Width(24), s.Height(24), s.TextColor(terminalError))
					})
					ui.Text(L("连接失败")).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(terminalInk))
					ui.Text(ts.err).Style(s.FontSize(12), s.TextColor(terminalError), s.TextAlign(s.Center)).Selectable()
					ui.Row().Style(s.Gap(8)).Children(func() {
						primaryIconButton(iconPlug, L("重试")).OnClick(func() {
							d.openTerminal(h.ID)
						})
						if hostproto.ProtocolOf(h) == ProtocolSSH && isAuthError(ts.err) {
							ui.Button(L("输入密码重试")).OnClick(func() {
								d.openAuthPrompt(h.ID, ts.err)
							})
						}
						if strings.Contains(ts.err, L("主机密钥")) {
							// TODO(mygo 1.0): this handler changes ts.err, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
							ui.Button(L("信任新指纹")).OnClick(func() {
								d.trustHost(h.ID)
								d.reloadHosts()
								ts.err = ""
								d.openTerminal(h.ID)
							})
						}
						ui.Button(L("编辑主机")).OnClick(func() {
							d.editHost(h)
						})
						if hostproto.ProtocolOf(h) == ProtocolSSH {
							ui.Button(L("凭据库")).OnClick(func() {
								d.openSettings()
							})
						}
					})
				})
			case ts.connecting.Load():
				ui.Column().Style(s.Grow(1), s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					if hostproto.ProtocolOf(h) == ProtocolSSH {
						ui.Text(L("正在建立 SSH 终端…")).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(terminalInk))
						ui.Text(L("使用所选凭据或主机保存的密码/密钥自动登录")).Style(s.FontSize(11), s.TextColor(terminalMuted))
					} else {
						ui.Textf(L("正在建立 %s 终端…"), hostproto.Label(h.Protocol)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(terminalInk))
						ui.Text(ternary(hostproto.ProtocolOf(h) == ProtocolSerial, L("串口数据会直接显示在终端中"), L("远端登录提示会直接显示在终端中"))).Style(s.FontSize(11), s.TextColor(terminalMuted))
					}
					ui.Spinner().Style(s.TextColor(terminalAccent))
				})
			case !connected && screenText == "":
				ui.Column().Style(s.Grow(1), s.Padding(20), s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					// TODO(mygo 1.0): .Background(terminalAccent.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(42), s.Height(42), s.Radius(21), s.Background(terminalAccent.Alpha(0.12)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Icon(iconTerminal).Style(s.Width(21), s.Height(21), s.TextColor(terminalAccent))
					})
					ui.Text(L("打开交互式终端")).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(terminalInk))
					ui.Text(L("连接后终端会自动获得焦点，可直接输入")).Style(s.FontSize(11), s.TextColor(terminalMuted))
					primaryIconButton(iconPlug, L("连接主机")).OnClick(func() {
						d.openTerminal(h.ID)
					})
				})
			default:
				canvas := d.terminalCanvas(h.ID, d.currentSession, ts, true)
				if connected && ts.wantFocus {
					// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
					canvas.Focus()
					ts.wantFocus = false
				}
			}

			d.commandDock(h.ID)
		})
	})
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
func (d *desk) hostModalView() {
	c := ui.Current()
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
		// TODO(mygo 1.0): c.OnWindowShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown
		ui.Shortcut(ui.Cmd, ui.KeyS, func() { d.saveHost() })
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		viewportH := c.Size().Get().Height
		scrollH := viewportH - 300
		if scrollH < 340 {
			scrollH = 340
		}
		if scrollH > 560 {
			scrollH = 560
		}
		// TODO(mygo 1.0): .Height(scrollH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		d.scrollPane("ui_host.go:1").Style(s.Height(scrollH)).Children(func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				ui.Row().Style(s.Gap(10)).Children(func() {
					ui.Field(L("名称"), func() {
						// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.hostForm.Name in a *ui.Signal and pass it
						ui.TextInput(bindStr(&d.hostForm.Name)).Placeholder(L("生产 Web 服务器")).Style(s.Height(34)).Label(L("名称"))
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
							// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep opt in a *ui.Signal and pass it
							// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							selectValue(opt, opts, func(v string) {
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
					// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep protocolOpt in a *ui.Signal and pass it
					// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					selectValue(protocolOpt, []string{"SSH", "Telnet", L("串口"), "FTP"}, func(v string) {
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
						d.invalidate()
					}).Label(L("协议"))
				}).Description(d.protocolDescription())
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
						// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep choice in a *ui.Signal and pass it
						// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
						selectValue(choice, opts, func(v string) {
							choice = v
							for i, name := range opts {
								if name == choice {
									d.hostForm.CredentialID = ids[i]
									break
								}
							}
							d.invalidate()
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
								// TODO(mygo 1.0): this handler changes d.hostModal, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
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
							// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.hostForm.Address in a *ui.Signal and pass it
							ui.TextInput(bindStr(&d.hostForm.Address)).Placeholder(L("10.0.0.12 或 example.com")).Style(s.Height(34)).Label(L("主机地址"))
						}).Style(s.Grow(1))
						ui.Field(L("端口"), func() {
							// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.hostForm.Port in a *ui.Signal and pass it
							ui.TextInput(bindStr(&d.hostForm.Port)).Placeholder("22").Style(s.Height(34), s.Width(90)).Label(L("端口"))
						})
					})
					if d.hostForm.CredentialID == "" {
						ui.Field(L("登录用户"), func() {
							// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.hostForm.Username in a *ui.Signal and pass it
							ui.TextInput(bindStr(&d.hostForm.Username)).Placeholder(L("例如 deploy；填 root 则直接以 root 登录")).Style(s.Height(34)).Label(L("登录用户"))
						}).Description(L("用户名就是执行身份：root 直接以 root 执行，不需要 root 密码；普通用户由编排选择 root 执行时用下面的密码 su 提权。"))
						authOpt := authModeLabel(d.hostForm.AuthMode)
						ui.Field(L("认证方式"), func() {
							// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep authOpt in a *ui.Signal and pass it
							// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
							selectValue(authOpt, []string{L("自动（已配置凭据）"), L("仅密码"), L("仅密钥")}, func(v string) {
								authOpt = v
								d.hostForm.AuthMode = authModeFromLabel(authOpt)
								d.invalidate()
							}).Label(L("认证方式"))
						}).Description(L("自动模式只使用已配置的私钥和密码，不会探测系统默认身份。"))

						ui.Field(L("私钥文件"), func() {
							ui.Row().Style(s.Gap(8)).Children(func() {
								// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.hostForm.KeyPath in a *ui.Signal and pass it
								ui.TextInput(bindStr(&d.hostForm.KeyPath)).Placeholder(L("留空使用默认凭据中的私钥")).Style(s.Height(34), s.Grow(1)).Label(L("私钥文件"))
								ui.Button(L("浏览…")).OnClick(func() {
									d.pickKey(&d.hostForm.KeyPath)
								})
							})
						})
						ui.Field(L("SSH 证书（可选）"), func() {
							ui.Row().Style(s.Gap(8)).Children(func() {
								// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.hostForm.CertificatePath in a *ui.Signal and pass it
								ui.TextInput(bindStr(&d.hostForm.CertificatePath)).Placeholder(L("留空自动查找 <私钥>-cert.pub")).Style(s.Height(34), s.Grow(1)).Label(L("SSH 证书"))
								ui.Button(L("浏览…")).OnClick(func() {
									d.pickCertificate(&d.hostForm.CertificatePath)
								})
							})
						}).Description(L("用于 CA 签发的 OpenSSH 证书；留空时自动读取私钥同目录的 -cert.pub。"))

						ui.Field(L("密码"), func() {
							ui.Row().Style(s.Gap(8)).Children(func() {
								// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.hostForm.Password in a *ui.Signal and pass it
								pw := ui.TextInput(bindStr(&d.hostForm.Password))
								pw.Placeholder(d.passwordPlaceholder())
								pw.Style(s.Height(34), s.Grow(1)).Label(L("密码"))
								if !d.hostForm.ShowPassword {
									pw.Password(true)
								}
								// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep d.hostForm.ShowPassword in a *ui.Signal and pass it
								ui.Checkbox(bindBool(&d.hostForm.ShowPassword), L("显示"))
							})
						}).Description(L("留空表示保持不变；新主机留空则使用默认密码。"))
						if d.hostForm.ID != "" {
							// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep d.hostForm.ClearPassword in a *ui.Signal and pass it
							ui.Checkbox(bindBool(&d.hostForm.ClearPassword), L("清除这台主机已保存的密码"))
						}

						ui.Field(L("密钥口令"), func() {
							// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.hostForm.Passphrase in a *ui.Signal and pass it
							ui.TextInput(bindStr(&d.hostForm.Passphrase)).Password(true).
								Placeholder(L("如私钥有口令，可在此填写")).Style(s.Height(34)).
								Label(L("密钥口令"))
						})
						if d.hostForm.ID != "" {
							// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep d.hostForm.ClearPassphrase in a *ui.Signal and pass it
							ui.Checkbox(bindBool(&d.hostForm.ClearPassphrase), L("清除这台主机已保存的密钥口令"))
						}

					}
					ui.Field(L("跳板机（可选）"), func() {
						// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.hostForm.ProxyJump in a *ui.Signal and pass it
						ui.TextInput(bindStr(&d.hostForm.ProxyJump)).Placeholder(L("主机别名，或 user@bastion:22")).Style(s.Height(34)).Label(L("跳板机"))
					}).Description(L("通过跳板机建立 SSH 连接；可填已导入的主机别名或 user@host:port。"))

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
						selectValue(proxyChoice, proxyOpts, func(v string) {
							proxyChoice = v
							for i, name := range proxyOpts {
								if name == v {
									d.hostForm.ProxyType = proxyIDs[i]
									break
								}
							}
							d.invalidate()
						}).Label(L("代理类型"))
					}).Description(L("SSH 可经 SOCKS5 或 HTTP CONNECT 代理连接；留空为直连。代理与跳板机同时填写时，先连代理，再由第一级跳板机转发。"))
					if d.hostForm.ProxyType != "" {
						ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
							ui.Field(L("代理地址"), func() {
								ui.TextInput(bindStr(&d.hostForm.ProxyAddress)).Placeholder("127.0.0.1").Style(s.Height(34)).Label(L("代理地址"))
							}).Style(s.Grow(1))
							ui.Field(L("代理端口"), func() {
								placeholder := "1080"
								if d.hostForm.ProxyType == "http" {
									placeholder = "8080"
								}
								ui.TextInput(bindStr(&d.hostForm.ProxyPort)).Placeholder(placeholder).Style(s.Height(34), s.Width(100)).Label(L("代理端口"))
							})
						})
						ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
							ui.Field(L("代理用户名"), func() {
								ui.TextInput(bindStr(&d.hostForm.ProxyUsername)).Placeholder(L("可选")).Style(s.Height(34)).Label(L("代理用户名"))
							}).Style(s.Grow(1))
							ui.Field(L("代理密码"), func() {
								pw := ui.TextInput(bindStr(&d.hostForm.ProxyPassword))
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
							// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.hostForm.KeepAliveInterval in a *ui.Signal and pass it
							ui.TextInput(bindStr(&d.hostForm.KeepAliveInterval)).Placeholder("30").Style(s.Height(34)).Label(L("保活间隔（秒）"))
						}).Style(s.Width(170))
						ui.Field(L("保活失败次数"), func() {
							// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.hostForm.KeepAliveCountMax in a *ui.Signal and pass it
							ui.TextInput(bindStr(&d.hostForm.KeepAliveCountMax)).Placeholder("3").Style(s.Height(34)).Label(L("保活失败次数"))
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
						// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep choice in a *ui.Signal and pass it
						// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
						selectValue(choice, opts, func(v string) {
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
						// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.hostForm.RootPassword in a *ui.Signal and pass it
						pw := ui.TextInput(bindStr(&d.hostForm.RootPassword))
						pw.Placeholder(ternary(d.hostForm.ID == "", L("输入 root 密码"), L("已保存的 root 密码不会显示；留空表示不修改")))
						pw.Style(s.Height(34)).
							Label(L("root 执行密码"))
						if !d.hostForm.ShowRootPassword {
							pw.Password(true)
						}
						// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep d.hostForm.ShowRootPassword in a *ui.Signal and pass it
						ui.Checkbox(bindBool(&d.hostForm.ShowRootPassword), L("显示"))
					}).Description(L("只在编排选择 root 执行、且登录用户不是 root 时通过 su 使用；终端不用这个密码。登录用户填 root 时无需填写。"))
					if d.hostForm.ID != "" {
						// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep d.hostForm.ClearRootPassword in a *ui.Signal and pass it
						ui.Checkbox(bindBool(&d.hostForm.ClearRootPassword), L("清除这台主机已保存的 root 执行密码"))
					}

				} else if d.hostForm.Protocol == ProtocolFTP {
					ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
						ui.Field(L("主机地址"), func() {
							// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.hostForm.Address in a *ui.Signal and pass it
							ui.TextInput(bindStr(&d.hostForm.Address)).Placeholder(L("10.0.0.12 或 ftp.example.com")).Style(s.Height(34)).Label(L("主机地址"))
						}).Style(s.Grow(1))
						ui.Field(L("端口"), func() {
							// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.hostForm.Port in a *ui.Signal and pass it
							ui.TextInput(bindStr(&d.hostForm.Port)).Placeholder("21").Style(s.Height(34), s.Width(90)).Label(L("端口"))
						})
					})
					ui.Field(L("用户名"), func() {
						// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.hostForm.Username in a *ui.Signal and pass it
						ui.TextInput(bindStr(&d.hostForm.Username)).Placeholder(L("留空为匿名登录")).Style(s.Height(34)).Label(L("用户名"))
					})
					ui.Field(L("密码"), func() {
						ui.Row().Style(s.Gap(8)).Children(func() {
							// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.hostForm.Password in a *ui.Signal and pass it
							pw := ui.TextInput(bindStr(&d.hostForm.Password))
							pw.Placeholder(d.passwordPlaceholder())
							pw.Style(s.Height(34), s.Grow(1)).Label(L("密码"))
							if !d.hostForm.ShowPassword {
								pw.Password(true)
							}
							// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep d.hostForm.ShowPassword in a *ui.Signal and pass it
							ui.Checkbox(bindBool(&d.hostForm.ShowPassword), L("显示"))
						})
					})
					if d.hostForm.ID != "" {
						// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep d.hostForm.ClearPassword in a *ui.Signal and pass it
						ui.Checkbox(bindBool(&d.hostForm.ClearPassword), L("清除这台主机已保存的密码"))
					}
					// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep d.hostForm.FTPS in a *ui.Signal and pass it
					ui.Checkbox(bindBool(&d.hostForm.FTPS), L("使用 FTPS（显式 TLS）"))
					ui.Text(L("连接后发送 AUTH TLS 并校验证书；服务器需支持显式 FTPS。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				} else if d.hostForm.Protocol == ProtocolTelnet {
					ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
						ui.Field(L("主机地址"), func() {
							// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.hostForm.Address in a *ui.Signal and pass it
							ui.TextInput(bindStr(&d.hostForm.Address)).Placeholder(L("10.0.0.12 或 example.com")).Style(s.Height(34)).Label(L("主机地址"))
						}).Style(s.Grow(1))
						ui.Field(L("端口"), func() {
							// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.hostForm.Port in a *ui.Signal and pass it
							ui.TextInput(bindStr(&d.hostForm.Port)).Placeholder("23").Style(s.Height(34), s.Width(90)).Label(L("端口"))
						})
					})
					ui.Text(L("Telnet 不加密传输，也不支持主机密钥校验。登录用户名和密码由远端提示，在终端中输入。")).
						Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				} else {
					ui.Field(L("串口设备"), func() {
						ui.Row().Style(s.Gap(8)).Children(func() {
							// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.hostForm.SerialPort in a *ui.Signal and pass it
							ui.TextInput(bindStr(&d.hostForm.SerialPort)).Placeholder("COM3 或 /dev/ttyUSB0").Style(s.Height(34), s.Grow(1)).Label(L("串口设备"))
							// TODO(mygo 1.0): this handler changes d.serialPorts, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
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
							// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep opt in a *ui.Signal and pass it
							// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
							selectValue(opt, opts, func(v string) {
								opt = v
								d.hostForm.SerialPort = opt
							}).Label(L("检测到的串口"))
						})
					}
					ui.Row().Style(s.Gap(10)).Children(func() {
						ui.Field(L("波特率"), func() {
							// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep d.hostForm.SerialBaud in a *ui.Signal and pass it
							ui.Select(bindStr(&d.hostForm.SerialBaud), []string{"1200", "2400", "4800", "9600", "19200", "38400", "57600", "115200", "230400"}).Label(L("波特率"))
						}).Style(s.Grow(1))
						ui.Field(L("数据位"), func() {
							// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep d.hostForm.SerialDataBits in a *ui.Signal and pass it
							ui.Select(bindStr(&d.hostForm.SerialDataBits), []string{"5", "6", "7", "8"}).Label(L("数据位"))
						}).Style(s.Grow(1))
						ui.Field(L("停止位"), func() {
							// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep d.hostForm.SerialStopBits in a *ui.Signal and pass it
							ui.Select(bindStr(&d.hostForm.SerialStopBits), []string{"1", "2"}).Label(L("停止位"))
						}).Style(s.Grow(1))
					})
					ui.Row().Style(s.Gap(10)).Children(func() {
						parityOpt := hostproto.SerialParityLabel(d.hostForm.SerialParity)
						ui.Field(L("校验位"), func() {
							// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep parityOpt in a *ui.Signal and pass it
							// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
							selectValue(parityOpt, []string{L("无校验"), L("奇校验"), L("偶校验")}, func(v string) {
								parityOpt = v
								d.hostForm.SerialParity = hostproto.SerialParityValue(parityOpt)
							}).Label(L("校验位"))
						}).Style(s.Grow(1))
						flowOpt := hostproto.SerialFlowLabel(d.hostForm.SerialFlow)
						ui.Field(L("流控"), func() {
							// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep flowOpt in a *ui.Signal and pass it
							// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
							selectValue(flowOpt, []string{L("无流控"), L("硬件 RTS/CTS"), L("软件 XON/XOFF")}, func(v string) {
								flowOpt = v
								d.hostForm.SerialFlow = hostproto.SerialFlowValue(flowOpt)
							}).Label(L("流控"))
						}).Style(s.Grow(1))
					})
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if d.hostForm.Err != "" {
					ui.Text(d.hostForm.Err).Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
				}
			})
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
		ProxyType:         h.ProxyType,
		ProxyAddress:      h.ProxyAddress,
		ProxyPort:         ternary(h.ProxyPort > 0, fmt.Sprintf("%d", h.ProxyPort), ""),
		ProxyUsername:     h.ProxyUsername,
		HasProxyPassword:  h.HasProxyPassword,
		FTPS:              h.FTPS,
		KeepAliveInterval: keepAliveIntervalValue(h),
		KeepAliveCountMax: keepAliveCountValue(h),
		LoginBlockID:      h.LoginBlockID,
	}
	d.serialPorts = serialport.Candidates()
	d.hostModal = true
	d.invalidate()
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
				d.closeModal(&d.hostModal)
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
	proxyPort := 0
	if s := strings.TrimSpace(f.ProxyPort); s != "" {
		v, err := strconv.Atoi(s)
		if err != nil || v < 1 || v > 65535 {
			d.hostForm.Err = L("代理端口需在 1 到 65535 之间")
			d.invalidate()
			return
		}
		proxyPort = v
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
		ProxyType:            strings.TrimSpace(f.ProxyType),
		ProxyAddress:         strings.TrimSpace(f.ProxyAddress),
		ProxyPort:            proxyPort,
		ProxyUsername:        strings.TrimSpace(f.ProxyUsername),
		ProxyPassword:        f.ProxyPassword,
		ProxyPasswordChanged: strings.TrimSpace(f.ProxyPassword) != "" || f.ClearProxyPassword,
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
		in.ProxyType = ""
		in.ProxyAddress = ""
		in.ProxyPort = 0
		in.ProxyUsername = ""
		in.ProxyPassword = ""
		in.ProxyPasswordChanged = false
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
			d.closeModal(&d.hostModal)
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
