package ui

import (
	"context"
	"errors"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
	"github.com/wuhen8/fletra/internal/term"
)

func (d *desk) terminalTab(h HostSummary) {
	ts := d.currentHostTerm()

	d.termSearchBar(ts)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(2), s.Gap(0), s.Radius(16), s.Background(terminalSurface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.Overflow(s.Clip)).Label(L("终端区域")).Children(func() {
			d.terminalConnRegion(ts, func() {
				d.hostTerminalBody(h, ts)
			})
			d.commandDock(h.ID)
		})
	})
}

// terminalConnRegion keeps the connecting/error/blank/canvas switch reactive to
// this session's own connection signal. The page and other terminals stay
// mounted, while a finished connect or failed attempt is shown immediately.
func (d *desk) terminalConnRegion(ts *termState, build func()) {
	if d.win == nil || ts == nil || ts.connVer == nil {
		// Windowless tests have no frame loop; a dynamic pane there outlives
		// the test window, so their update paths rebuild the whole page.
		d.buildRegion(build)
		return
	}
	d.terminalConnDynamic(ts, build)
}

// terminalConnDynamic mounts the connection slot as a MyGo Dynamic keyed by
// this session's signal. It is separate so tests can exercise the dynamic path
// without a native window.
func (d *desk) terminalConnDynamic(ts *termState, build func()) {
	ui.DynamicOn(ts.connVer.Get, func(int) {
		d.buildRegion(build)
	})
}

func (d *desk) hostTerminalBody(h HostSummary, ts *termState) {
	screenText := strings.TrimSpace(ts.emu.String())
	connected := ts.shellWriter() != nil
	switch {
	case ts.err != "":
		ui.Column().Style(s.Grow(1), s.Padding(28), s.Gap(10), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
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
			canvas.Focus()
			ts.wantFocus = false
		}
	}
}

func (d *desk) disconnectHost(id string) {
	d.forceDisconnectHostFully(id)
	d.updateToast(func() {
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
		wasConnecting := ts.connecting.Swap(false)
		ts.clearShell()
		ts.connInfo = ConnectResult{}
		if wasConnecting {
			d.bumpTermConn(ts)
		}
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
	d.bumpTermConn(ts)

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
			d.updateHostStatus(func() {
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
				d.bumpTermConn(ts)
			})
			return
		}
		if sh == nil {
			d.updateHostStatus(func() {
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
				d.bumpTermConn(ts)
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
			d.updateOutput(func() {
				if !ts.currentAttempt(attempt) {
					return
				}
				if ts.emu != nil {
					title, cwd, notice := ts.title, ts.cwd, d.notice
					ts.feed(data)
					if d.win != nil && ts.handle.Valid() {
						// A visible canvas redraws itself; a hidden tab keeps
						// its emulator state and paints when it is shown.
						ts.handle.Repaint()
					}
					if d.win != nil && (ts.title != title || ts.cwd != cwd || d.notice != notice) {
						d.bumpView()
					}
					if d.win != nil && ts.title != title {
						d.syncDetachedTitles()
					}
					if d.win != nil && d.notice != notice {
						d.refreshDetachedWindows()
					}
				}
			})
		})
		sh.SetClosed(func(reason string) {
			d.updateHostStatus(func() {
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
		d.updateHostStatus(func() {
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
			}
			d.bumpTermConn(ts)
			if !closed {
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
