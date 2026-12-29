package ui

import (
	"fmt"
	"strings"

	"github.com/wuhen8/fletra/internal/commandblock"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
)

func normalizeTerminalView(v string) string {
	if v == "tiles" {
		return "tiles"
	}
	return "tabs"
}

func terminalViewLabel(v string) string {
	if normalizeTerminalView(v) == "tiles" {
		return L("平铺视图")
	}
	return L("标签视图")
}

func (d *desk) terminalTabs() []workTab {
	out := make([]workTab, 0, len(d.tabs))
	for _, t := range d.hostTabs() {
		if !t.Detached {
			out = append(out, t)
		}
	}
	for _, t := range d.tabs {
		if t.Kind != "local" || t.Detached {
			continue
		}
		if ls, ok := d.locals[t.HostID]; ok && ls != nil {
			out = append(out, t)
		}
	}
	return out
}

func (d *desk) terminalTilesActive() bool {
	return d.termViewMode == "tiles" && d.screen == screenTerms && len(d.terminalTabs()) > 1
}

func (d *desk) showHostTerminal(hostID string) {
	d.showHostSession(hostID, d.sessionForHost(hostID))
}

func (d *desk) showHostSession(hostID, session string) {
	tabID := "host:" + hostID
	if tab := d.hostTabForSession(session); tab != nil {
		tabID = tab.ID
	}
	d.lastTermTab = tabID
	d.termFocus = "host"
	d.current = hostID
	d.currentSession = session
	// Only keep the one-screen grid when it is already visible. Opening a
	// connection from a host page must stay on that host page instead of
	// flashing the tiled view first.
	if d.screen == screenTerms && d.termViewMode == "tiles" && len(d.hostTabs()) > 1 {
		return
	}
	d.screen = screenHost
}

func (d *desk) openTermsView() {
	d.invalidateTerminalFrames()
	defer d.trimTerminalFrameCaches()
	tabs := d.terminalTabs()
	if len(tabs) == 0 {
		d.toastErr(L("还没有已打开的终端"))
		return
	}
	// A tiled screen and the tiled view mode must never diverge: sync input
	// is deliberately gated on terminalTilesActive().
	d.termViewMode = "tiles"
	found := false
	for _, t := range tabs {
		if t.Kind == "host" && d.termFocus != "local" && t.HostID == d.current {
			found = true
			break
		}
		if t.Kind == "local" && d.termFocus == "local" && t.HostID == d.currentLocal {
			found = true
			break
		}
	}
	if !found {
		if tabs[0].Kind == "local" {
			d.termFocus = "local"
			d.currentLocal = tabs[0].HostID
		} else {
			d.termFocus = "host"
			d.current = tabs[0].HostID
			d.currentSession = tabSession(tabs[0])
		}
	}
	if d.termFocus == "host" {
		if tab := d.currentHostTab(); tab != nil && tab.HostID == d.current {
			d.currentSession = tabSession(*tab)
		}
	}
	d.screen = screenTerms
}

// toggleTerminalTilesView is the single route used by the tab-bar button,
// the terminal context menu and the settings shortcut. Entering tiles updates
// the persisted view mode so sync input is available and survives reopening.
func (d *desk) toggleTerminalTilesView() {
	if d.screen == screenTerms {
		d.setTerminalViewMode("tabs")
		return
	}
	d.setTerminalViewMode("tiles")
}

func gridShape(n int) (int, int) {
	switch {
	case n <= 1:
		return 1, 1
	case n == 2:
		return 2, 1
	case n <= 4:
		return 2, 2
	case n <= 6:
		return 3, 2
	case n <= 9:
		return 3, 3
	case n <= 12:
		return 4, 3
	default:
		return 4, (n + 3) / 4
	}
}

func gridTracks(n int) []s.Track {
	tracks := make([]s.Track, n)
	for i := range tracks {
		tracks[i] = s.Fr(1)
	}
	return tracks
}

func (d *desk) termsView() {
	tabs := d.terminalTabs()
	if len(tabs) == 0 {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Width(48), s.Height(48), s.Radius(24), s.Background(s.Palette.Accent.Alpha(0.1)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(iconLayers).Style(s.Width(24), s.Height(24), s.TextColor(s.Palette.Accent))
			})
			ui.Text(L("还没有已打开的终端")).Style(s.FontSize(15), s.FontWeight(s.Bold))
			ui.Text(L("打开主机或本地终端后，可以在这里平铺显示。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			primaryIconButton(iconTerminal, L("新建本地终端")).OnClick(func() {
				d.openLocalTerminal()
			})
		})
		return
	}
	found := false
	for _, tab := range tabs {
		if tab.Kind == "host" && d.termFocus != "local" && tab.HostID == d.current {
			found = true
			break
		}
		if tab.Kind == "local" && d.termFocus == "local" && tab.HostID == d.currentLocal {
			found = true
			break
		}
	}
	if !found {
		if tabs[0].Kind == "local" {
			d.termFocus = "local"
			d.currentLocal = tabs[0].HostID
		} else {
			d.termFocus = "host"
			d.current = tabs[0].HostID
		}
	}
	cols, rows := gridShape(len(tabs))
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 10, 6, 10), s.Gap(8)).Children(func() {
		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Gap(8), s.Columns(s.Tracks(gridTracks(cols)...)), s.Rows(s.Tracks(gridTracks(rows)...))).Children(func() {
			for _, tab := range tabs {
				d.termTile(tab)
			}
		})
	})
}

func (d *desk) localTermTile(tab workTab) {
	ls := d.locals[tab.HostID]
	if ls == nil {
		return
	}
	focused := d.termFocus == "local" && d.currentLocal == tab.HostID
	border := s.Palette.Border
	if focused {
		border = s.Palette.Accent.Alpha(0.55)
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0), s.Radius(14), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(border), s.Overflow(s.Clip), s.Hover(s.BorderColor(s.Palette.Accent.Alpha(0.25)))).Children(func() {
		row := ui.Row().Style(s.Padding(5, 8), s.Gap(6), s.Align(s.Center), s.Background(s.Palette.SurfaceHover), s.Radius(13, 13, 0, 0)).Children(func() {
			statusDot(localStatusKeyFor(ls), 6)
			ui.Icon(iconTerminal).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Accent))
			ui.Text(ls.Title).Style(s.FontSize(11), s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1))
			ui.Text(localStatusTextFor(ls)).Style(s.FontSize(10), s.TextColor(statusColor(localStatusKeyFor(ls))))
			if d.localSessionRunning(ls) {
				iconButton(iconRefresh, L("重启")).OnClick(func() {
					d.restartLocalSession(ls.ID)
				})
			}
			iconButton(iconX, L("关闭终端")).OnClick(func() {
				d.requestCloseTabs([]workTab{tab})
			})
		})
		row.OnClick(func() {
			d.termFocus = "local"
			d.currentLocal = tab.HostID
			if ls.Term != nil {
				ls.Term.wantFocus = true
			}
		})
		screenText := ""
		if ls.Term != nil && ls.Term.emu != nil {
			screenText = strings.TrimSpace(ls.Term.emu.String())
		}
		ui.Column().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			switch {
			case ls.Err != "":
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Padding(10)).Children(func() {
					ui.Text(L("本地终端启动失败")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger))
					ui.Text(ls.Err).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.MaxLines(2)).Selectable()
					ui.Button(L("重试")).OnClick(func() {
						d.startLocalSession(ls)
					})
				})
			case ls.Starting && ls.WaitLayout:
				// The tile is the only canvas that can measure this terminal, so
				// keep it mounted until the shell starts at the measured grid.
				d.localTerminalCanvas(ls, ls.Term, false)
			case ls.Starting:
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
					ui.Spinner()
					ui.Text(L("正在启动本地 Shell…")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				})
			case !d.localSessionRunning(ls) && screenText == "":
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
					ui.Text(L("本地 Shell 已结束")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
					ui.Button(L("重新启动")).OnClick(func() {
						d.startLocalSession(ls)
					})
				})
			default:
				if focused {
					d.termSearchBar(ls.Term)
				}
				canvas := d.localTerminalCanvas(ls, ls.Term, focused)
				if focused && d.localSessionRunning(ls) && ls.Term.wantFocus && !ls.Term.search.active {
					canvas.Focus()
					ls.Term.wantFocus = false
				}
			}
		})
	})
}

func (d *desk) termTile(tab workTab) {
	if tab.Kind == "local" {
		d.localTermTile(tab)
		return
	}
	h := hostSummaryOr(d, tab.HostID)
	ts := d.termForSession(tabSession(tab))
	d.terminalConnRegion(ts, func() {
		d.hostTermTile(tab, h, ts)
	})
}

func (d *desk) hostTermTile(tab workTab, h HostSummary, ts *termState) {
	st := d.status[tab.HostID]
	if ts.connecting.Load() {
		st = "connecting"
	}
	focused := d.termFocus != "local" && d.current == tab.HostID
	border := s.Palette.Border
	if focused {
		border = s.Palette.Accent.Alpha(0.55)
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0), s.Radius(14), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(border), s.Overflow(s.Clip), s.Hover(s.BorderColor(s.Palette.Accent.Alpha(0.25)))).Children(func() {
		row := ui.Row().Style(s.Padding(5, 8), s.Gap(6), s.Align(s.Center), s.Background(s.Palette.SurfaceHover), s.Radius(13, 13, 0, 0)).Children(func() {
			statusDot(st, 6)
			ui.Text(h.Name).Style(s.FontSize(11), s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1))
			ui.Text(statusText(st)).Style(s.FontSize(10), s.TextColor(statusColor(st)))
			iconButton(iconEdit, ternary(hostproto.IsAgent(h.Protocol), L("Agent 概况"), L("打开主机概况"))).OnClick(func() {
				d.openHost(tab.HostID)
				d.sidePanel = sidePanelStats
				if !hostproto.IsAgent(h.Protocol) {
					d.loadHostStats(h, true)
				}
			})
			iconButton(iconX, L("关闭终端")).OnClick(func() {
				d.requestCloseTabs([]workTab{tab})
			})
		})
		row.OnClick(func() {
			d.termFocus = "host"
			d.current = tab.HostID
			d.currentSession = tabSession(tab)
			if ts := d.terms[tabSession(tab)]; ts != nil {
				ts.wantFocus = true
			}
		})
		ui.Column().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			switch {
			case ts.err != "":
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Padding(10)).Children(func() {
					ui.Text(L("连接失败")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger))
					ui.Text(ts.err).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.MaxLines(2)).Selectable()
					ui.Button(L("重试")).OnClick(func() {
						d.openTerminalInSession(tab.HostID, tabSession(tab))
					})
				})
			case ts.connecting.Load():
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
					ui.Spinner()
					ui.Text(L("正在连接…")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				})
			case ts.shellWriter() == nil && strings.TrimSpace(ts.emu.String()) == "":
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
					ui.Text(L("终端未连接")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
					ui.Button(L("连接")).OnClick(func() {
						d.openTerminal(tab.HostID)
					})
				})
			default:
				if focused {
					d.termSearchBar(ts)
				}
				canvas := d.terminalCanvas(tab.HostID, tabSession(tab), ts, focused)
				if focused && ts.shellWriter() != nil && ts.wantFocus {
					canvas.Focus()
					ts.wantFocus = false
				}
			}
		})
	})
}

func (d *desk) terminalCanvas(hostID, session string, ts *termState, focused bool) ui.Element {
	canvas := ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Cursor(s.CursorText), s.Background(terminalSurface)).Focusable().FocusRing(false).
		Label(L("主机终端 ") + hostSummaryOr(d, hostID).Name)
	d.wireTerminal(ts, canvas, func(ev ui.InputEvent) { d.terminalInput(ts, ev) })
	ts.handle = canvas
	canvas.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind != ui.PointerPress || ev.Button != 0 {
			return
		}
		d.termFocus = "host"
		d.current = hostID
		d.currentSession = session
		ts.handle.Focus()
	})
	canvas.Draw(func(p *ui.Painter, r ui.Rect) {
		d.drawTerminalLocked(p, r, ts, ts.handle.Focused())
	})
	canvas.OnClick(func() {
		d.termFocus = "host"
		d.current = hostID
		d.currentSession = session
		ts.handle.Focus()
	})
	return d.withTerminalMenu(canvas, ts, func(m *ui.Menu) { d.terminalOptionsMenuFor(m, hostID, session) })
}

// withTerminalMenu draws terminal menus inside the window with MyGo's
// PopoverMenu. System menus run their item clicks outside the window's event
// loop, where a paste asked for a repaint but the window waited for the next
// pointer event before showing it. When right-click paste is enabled and the
// terminal is connected, no menu is attached so the secondary press reaches
// terminalPointer and pastes directly.
func (d *desk) withTerminalMenu(canvas ui.Element, ts *termState, build func(*ui.Menu)) ui.Element {
	if d.settings.RightClickPaste && ts != nil && ts.shellWriter() != nil {
		return canvas
	}
	return canvas.PopoverMenu(build)
}

func (d *desk) commandInputPanel(activeID string) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Gap(6), s.Padding(8, 10, 8, 10), s.Radius(14), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border)).Label(L("底栏面板")).Children(func() {
		area := d.textAreaField(&d.commandText)
		area.Placeholder(L("输入命令，Enter 发送，Shift+Enter 换行；加密变量发送时替换，输出显示 ***"))
		area.Style(s.Grow(1), s.MinHeight(72), s.Font("monospace"), s.FontSize(12), s.Width(s.Fill)).Label(L("命令输入框"))

		area.OnTextKey(func(k ui.TextKey) bool {
			if k.Key != ui.KeyEnter || k.Mods != 0 {
				return false
			}
			if d.sendCommandLine(k.Text(), activeID) {
				k.SetText("")
			}
			return true
		})
		area.ContextMenu(d.commandBarMenu)

		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(L("发送目标")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			d.commandTargetSegmented()
			ui.Row().Style(s.Grow(1))
			primaryIconButton(iconPlay, L("发送")).OnClick(func() {
				d.sendCommandLine(d.commandText, activeID)
			})
		})
	})
}

func (d *desk) commandBlocksPanel(activeID string) {
	blocks := d.settings.CommandBlocks
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Gap(6), s.Padding(8, 10, 8, 10), s.Radius(14), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border)).Label(L("底栏面板")).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(L("代码块")).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
			if len(blocks) > 0 {
				ui.Textf("%d", len(blocks)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			}
			ui.Row().Style(s.Grow(1))
			if len(blocks) == 0 {
				ui.Text(L("还没有代码块，点右侧加号添加")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			}
			iconButton(iconPlus, L("添加代码块")).OnClick(func() {
				d.openCommands()
			})
		})

		if len(blocks) > 0 {
			d.scrollPane("ui_terms.go:1").Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Gap(4)).Children(func() {
					for i := range blocks {
						b := blocks[i]
						row := ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Align(s.Center), s.Padding(7, 9, 7, 9), s.Background(s.Palette.
							SurfaceHover), s.Radius(8)).Tooltip(b.Command).ContextMenu(func(m *ui.Menu) {
							m.Item(L("编辑代码块")).OnClick(func() {
								d.openCommandEdit(b.ID)
							})
							m.Separator()
							m.Item(L("删除代码块")).Danger().OnClick(func() {
								d.deleteCommandBlock(b.ID)
							})
						}).Children(func() {
							ui.Icon(iconCode).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Accent))
							ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
								ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
									ui.Text(b.Name).Style(s.FontSize(11), s.FontWeight(s.Bold), s.SingleLine(true))
									if _, interactive, err := commandblock.Parse(b.Command); err == nil && interactive {
										ui.Text(L("含动作")).Style(s.FontSize(8), s.TextColor(s.Palette.Accent))
									}
								})
								ui.Text(b.Command).Style(s.Font("monospace"), s.FontSize(9), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
							})
						})
						row.Style(s.Hover(s.Background(s.Palette.Accent.Alpha(0.08))))
						row.OnClick(func() {
							d.sendCommand(b.Command, activeID, false)
						})
					}
				})
			})
		}

		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(L("发送目标")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			d.commandTargetSegmented()
			ui.Row().Style(s.Grow(1))
			ui.Text(L("点击执行；含动作的代码块只发送到当前激活窗口")).Style(s.FontSize(9), s.TextColor(s.Palette.TextMuted))
		})
	})
}

func (d *desk) commandTargetSegmented() {
	index := ui.NewSignal(0)
	if d.commandTarget == "all" {
		index.Set(1)
	}
	seg := ui.Segmented(index, L("激活窗口"), L("全部窗口")).Label(L("发送目标"))
	seg.OnChange(func() {
		if index.Get() == 1 {
			d.setCommandTarget("all")
		} else {
			d.setCommandTarget("active")
		}
	})
}

// terminalState resolves both SSH host terminals and local PTY terminals by
// the same tab id. Host ids come from the host list; local ids use the local:
// prefix. Command sending and target selection should not need a second path.
func (d *desk) terminalState(id string) *termState {
	if id == "" {
		return nil
	}
	if ls := d.localSession(id); ls != nil {
		return ls.Term
	}
	if ts := d.terms[id]; ts != nil {
		return ts
	}
	if id == d.current && d.currentSession != "" {
		return d.terms[d.currentSession]
	}
	return nil
}

// openTerminalIDs returns every open host or local terminal in tab order.
func (d *desk) openTerminalIDs() []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(d.tabs))
	for _, t := range d.tabs {
		if t.Kind != "host" && t.Kind != "local" {
			continue
		}
		id := t.HostID
		if t.Kind == "host" {
			id = tabSession(t)
		}
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func (d *desk) activeTerminalID() string {
	switch d.screen {
	case screenLocal:
		return d.currentLocal
	case screenHost:
		if d.termFocus == "host" && d.currentSession != "" {
			return d.currentSession
		}
		return d.current
	case screenTerms:
		if d.termFocus == "local" {
			return d.currentLocal
		}
		if d.currentSession != "" {
			return d.currentSession
		}
		return d.current
	}
	return ""
}

func (d *desk) commandTargetIDs(activeID string) []string {
	if d.commandTarget == "all" {
		return d.openTerminalIDs()
	}
	if activeID == "" {
		activeID = d.activeTerminalID()
	}
	if activeID == "" && d.screen == screenTerms {
		if tabs := d.terminalTabs(); len(tabs) > 0 {
			if tabs[0].Kind == "local" {
				activeID = tabs[0].HostID
			} else {
				activeID = tabSession(tabs[0])
			}
		}
	}
	if activeID == "" {
		return nil
	}
	return []string{activeID}
}

func (d *desk) sendCommandLine(command, activeID string) bool {
	return d.sendCommand(command, activeID, true)
}

func (d *desk) sendCommand(command, activeID string, clearInput bool) bool {
	actions, interactive, err := commandblock.Parse(command)
	if err != nil {
		d.toastErr(err.Error())
		return false
	}
	if interactive {
		return d.startInteractiveBlock(actions, activeID, clearInput)
	}
	if commandblock.HasUnescapedSecretRef(command) {
		return d.sendSecretCommand(command, activeID, clearInput)
	}
	return d.sendPlainCommand(commandblock.UnescapeText(command), activeID, clearInput)
}

// writePlainCommand is the low-level one-shot command write used by both
// manual code-block sends and the login runner. Text pasted as a command
// keeps its internal newlines; only trailing line breaks are removed before
// the final Enter so a trailing blank line cannot execute twice.
func writePlainCommand(ts *termState, sh termWriter, command string) error {
	command = strings.TrimRight(command, "\r\n")
	if strings.TrimSpace(command) == "" {
		return nil
	}
	return ts.pushInputSync(sh, []byte(command+"\r"))
}

func (d *desk) sendPlainCommand(command, activeID string, clearInput bool) bool {
	command = strings.TrimRight(command, "\r\n")
	if strings.TrimSpace(command) == "" {
		return false
	}
	ids := d.commandTargetIDs(activeID)
	sent := 0
	for _, id := range ids {
		ts := d.terminalState(id)
		if ts == nil || ts.shellWriter() == nil {
			continue
		}
		if err := ts.pushInput([]byte(command + "\r")); err != nil {
			d.toastErr(L("发送命令失败：") + err.Error())
			return false
		}
		sent++
	}
	if sent == 0 {
		if d.commandTarget == "all" {
			d.toastErr(L("没有已连接的终端"))
		} else {
			d.toastErr(L("当前窗口没有已连接的终端"))
		}
		return false
	}
	if clearInput {
		d.commandText = ""
	}
	d.toast(fmt.Sprintf(L("命令已发送到 %d 个终端"), sent))
	return true
}

// sendSecretCommand expands encrypted values directly into the command
// text. The old staging path wrote a temporary script and sourced it, which
// made the terminal show a long nohup/.fletra-*.sh line. Values are added to
// the output masker before the write, so the echoed command and program
// output show *** instead. The shell history still receives the value, as
// discussed; this path does not try to rewrite history.
func (d *desk) sendSecretCommand(command, activeID string, clearInput bool) bool {
	command = strings.TrimRight(command, "\r\n")
	if strings.TrimSpace(command) == "" {
		return false
	}
	expanded, values, err := commandblock.ExpandCommand(d.app.SecretVariableValue, command)
	if err != nil {
		d.toastErr(err.Error())
		return false
	}
	ids := d.commandTargetIDs(activeID)
	targets := make([]*termState, 0, len(ids))
	for _, id := range ids {
		ts := d.terminalState(id)
		if ts == nil || ts.shellWriter() == nil {
			continue
		}
		hostID := id
		if h := d.sessionHost(id); h != "" {
			hostID = h
		}
		if h, ok := d.host(hostID); ok && !hostproto.IsSSH(h.Protocol) {
			d.toastErr(fmt.Sprintf(L("「%s」是 %s 终端，不能使用加密变量；加密变量只支持 SSH 或本地终端"), h.Name, hostproto.Label(h.Protocol)))
			return false
		}
		targets = append(targets, ts)
	}
	sent := 0
	failed := 0
	for _, ts := range targets {
		ts.addSecretMasks(values)
		if err := ts.pushInput([]byte(expanded + "\r")); err != nil {
			failed++
			d.toastErr(L("发送命令失败：") + err.Error())
			continue
		}
		sent++
	}
	if sent == 0 {
		if d.commandTarget == "all" || failed == 0 {
			d.toastErr(L("没有已连接的终端"))
		}
		return false
	}
	if clearInput {
		d.commandText = ""
	}
	if failed > 0 {
		d.toast(fmt.Sprintf(L("命令已发送到 %d 个终端，%d 个失败；加密值显示为 ***"), sent, failed))
		return true
	}
	d.toast(fmt.Sprintf(L("命令已发送到 %d 个终端；加密值显示为 ***"), sent))
	return true
}
