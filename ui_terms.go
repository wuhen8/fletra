package main

import (
	"fmt"
	"strings"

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

func gridTracks(n int) []ui.Track {
	tracks := make([]ui.Track, n)
	for i := range tracks {
		tracks[i] = ui.Fr(1)
	}
	return tracks
}

func (d *desk) termsView(c *ui.Context) {
	t := c.Theme()
	tabs := d.terminalTabs()
	if len(tabs) == 0 {
		ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Gap(10).Children(func() {
			ui.Row(c).Size(48, 48).Radius(24).Background(t.Accent.Alpha(0.1)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, iconLayers).Size(24, 24).TextColor(t.Accent)
			})
			ui.Text(c, L("还没有已打开的终端")).FontSize(15).Bold()
			ui.Text(c, L("打开主机或本地终端后，可以在这里平铺显示。")).FontSize(11).TextColor(t.TextMuted)
			if ui.Button(c, L("返回总览")).Clicked() {
				d.goOverview()
			}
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
	ui.Column(c).Grow(1).Fill().Padding(10, 12, 8, 12).Gap(8).Children(func() {
		ui.Grid(c).Grow(1).FillWidth().ColumnTracks(gridTracks(cols)...).RowTracks(gridTracks(rows)...).Gap(8).Children(func() {
			for _, tab := range tabs {
				d.termTile(c, tab)
			}
		})
		d.commandDock(c, d.current)
	})
}

func (d *desk) localTermTile(c *ui.Context, tab workTab) {
	t := c.Theme()
	ls := d.locals[tab.HostID]
	if ls == nil {
		return
	}
	focused := d.termFocus == "local" && d.currentLocal == tab.HostID
	border := t.Border
	if focused {
		border = t.Accent.Alpha(0.55)
	}
	tile := ui.Column(c).Fill().Gap(0).Radius(14).Background(t.Surface).
		Border(1, border).Clip().Children(func() {
		row := ui.Row(c).Padding(5, 8).Gap(6).AlignItems(ui.Center).Background(t.SurfaceHover).Radius(13, 13, 0, 0).Children(func() {
			statusDot(c, localStatusKeyFor(ls), 6)
			ui.Icon(c, iconTerminal).Size(13, 13).TextColor(t.Accent)
			ui.Text(c, ls.Title).FontSize(11).Bold().SingleLine().Grow(1)
			ui.Text(c, localStatusTextFor(ls)).FontSize(10).TextColor(statusColor(c, localStatusKeyFor(ls)))
			if d.localSessionRunning(ls) && iconButton(c, iconRefresh, L("重启")).Clicked() {
				d.restartLocalSession(ls.ID)
			}
			if iconButton(c, iconX, L("关闭终端")).Clicked() {
				d.requestCloseTabs([]workTab{tab})
			}
		})
		if row.Clicked() {
			d.termFocus = "local"
			d.currentLocal = tab.HostID
			if ls.Term != nil {
				ls.Term.wantFocus = true
			}
		}
		screenText := ""
		if ls.Term != nil && ls.Term.emu != nil {
			screenText = strings.TrimSpace(ls.Term.emu.String())
		}
		ui.Column(c).Grow(1).FillWidth().Children(func() {
			switch {
			case ls.Err != "":
				ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Gap(6).Padding(10).Children(func() {
					ui.Text(c, L("本地终端启动失败")).FontSize(11).Bold().TextColor(t.Danger)
					ui.Text(c, ls.Err).FontSize(10).TextColor(t.TextMuted).MaxLines(2).Selectable()
					if ui.Button(c, L("重试")).Clicked() {
						d.startLocalSession(ls)
					}
				})
			case ls.Starting:
				ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Gap(6).Children(func() {
					ui.Spinner(c)
					ui.Text(c, L("正在启动本地 Shell…")).FontSize(10).TextColor(t.TextMuted)
				})
			case !d.localSessionRunning(ls) && screenText == "":
				ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Gap(6).Children(func() {
					ui.Text(c, L("本地 Shell 已结束")).FontSize(10).TextColor(t.TextMuted)
					if ui.Button(c, L("重新启动")).Clicked() {
						d.startLocalSession(ls)
					}
				})
			default:
				if focused {
					d.termSearchBar(c, ls.Term)
				}
				canvas := d.localTerminalCanvas(c, ls, ls.Term, focused)
				if focused && d.localSessionRunning(ls) && ls.Term.wantFocus && !ls.Term.search.active {
					canvas.Focus()
					ls.Term.wantFocus = false
				}
			}
		})
	})
	if tile.Hovered() && !focused {
		tile.BorderColor(t.Accent.Alpha(0.25))
	}
}

func (d *desk) termTile(c *ui.Context, tab workTab) {
	if tab.Kind == "local" {
		d.localTermTile(c, tab)
		return
	}
	t := c.Theme()
	h := hostSummaryOr(d, tab.HostID)
	ts := d.termForSession(tabSession(tab))
	st := d.status[tab.HostID]
	if ts.connecting.Load() {
		st = "connecting"
	}
	focused := d.termFocus != "local" && d.current == tab.HostID
	border := t.Border
	if focused {
		border = t.Accent.Alpha(0.55)
	}
	tile := ui.Column(c).Fill().Gap(0).Radius(14).Background(t.Surface).
		Border(1, border).Clip().Children(func() {
		row := ui.Row(c).Padding(5, 8).Gap(6).AlignItems(ui.Center).Background(t.SurfaceHover).Radius(13, 13, 0, 0).Children(func() {
			statusDot(c, st, 6)
			ui.Text(c, h.Name).FontSize(11).Bold().SingleLine().Grow(1)
			ui.Text(c, statusText(st)).FontSize(10).TextColor(statusColor(c, st))
			if iconButton(c, iconEdit, ternary(hostproto.IsAgent(h.Protocol), L("Agent 概况"), L("打开主机概况"))).Clicked() {
				d.openHost(tab.HostID)
				d.sidePanel = sidePanelStats
				if !hostproto.IsAgent(h.Protocol) {
					d.loadHostStats(h, true)
				}
			}
			if iconButton(c, iconX, L("关闭终端")).Clicked() {
				d.requestCloseTabs([]workTab{tab})
			}
		})
		if row.Clicked() {
			d.termFocus = "host"
			d.current = tab.HostID
			d.currentSession = tabSession(tab)
			if ts := d.terms[tabSession(tab)]; ts != nil {
				ts.wantFocus = true
			}
		}
		ui.Column(c).Grow(1).FillWidth().Children(func() {
			switch {
			case ts.err != "":
				ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Gap(6).Padding(10).Children(func() {
					ui.Text(c, L("连接失败")).FontSize(11).Bold().TextColor(t.Danger)
					ui.Text(c, ts.err).FontSize(10).TextColor(t.TextMuted).MaxLines(2).Selectable()
					if ui.Button(c, L("重试")).Clicked() {
						d.openTerminalInSession(tab.HostID, tabSession(tab))
					}
				})
			case ts.connecting.Load():
				ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Gap(6).Children(func() {
					ui.Spinner(c)
					ui.Text(c, L("正在连接…")).FontSize(10).TextColor(t.TextMuted)
				})
			case ts.shellWriter() == nil && strings.TrimSpace(ts.emu.String()) == "":
				ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Gap(6).Children(func() {
					ui.Text(c, L("终端未连接")).FontSize(10).TextColor(t.TextMuted)
					if ui.Button(c, L("连接")).Clicked() {
						d.openTerminal(tab.HostID)
					}
				})
			default:
				d.current = tab.HostID
				d.currentSession = tabSession(tab)
				d.termFocus = "host"
				if focused {
					d.termSearchBar(c, ts)
				}
				canvas := d.terminalCanvas(c, tab.HostID, tabSession(tab), ts, focused)
				if focused && ts.shellWriter() != nil && ts.wantFocus {
					canvas.Focus()
					ts.wantFocus = false
				}
			}
		})
	})
	if tile.Hovered() && !focused {
		tile.BorderColor(t.Accent.Alpha(0.25))
	}
}

func (d *desk) terminalCanvas(c *ui.Context, hostID, session string, ts *termState, focused bool) ui.Element {
	canvas := ui.Box(c).Grow(1).FillWidth().FillHeight().Focusable().FocusRing(false).
		Label(L("主机终端 ") + hostSummaryOr(d, hostID).Name).Cursor(ui.CursorText).
		TextCaret(ts.inputCaret()).InputMethod(!d.settings.TerminalDisableIME).
		Bind(&ts.handle).
		Background(terminalSurface).
		Draw(func(p *ui.Painter, r ui.Rect) {
			d.drawTerminalLocked(p, r, ts, ts.handle.Focused(c))
		}).
		OnClick(func() {
			d.termFocus = "host"
			d.current = hostID
			d.currentSession = session
			ts.handle.Focus(c)
		}).
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown {
				if ev.Button == 1 {
					if d.settings.RightClickPaste && ts.shellWriter() != nil {
						d.current = hostID
						d.currentSession = session
						ts.handle.Focus(c)
						d.pasteTerminal(ts)
						return true
					}
					return false
				}
				if ev.Button != 0 {
					return false
				}
				d.termFocus = "host"
				d.current = hostID
				d.currentSession = session
				ts.handle.Focus(c)
			}
			d.terminalInput(c, ts, ev)
			return true
		})
	canvas.PopoverMenu(func(m *ui.Menu) { d.terminalOptionsMenuFor(m, hostID, session) })
	return canvas
}

const (
	defaultDockHeight float32 = 280
	minDockHeight     float32 = 180
	maxDockHeight     float32 = 420
)

func (d *desk) dockAreaHeight() float32 {
	h := d.dockHeight
	if h <= 0 {
		h = defaultDockHeight
	}
	if h < minDockHeight {
		return minDockHeight
	}
	if h > maxDockHeight {
		return maxDockHeight
	}
	return h
}

func (d *desk) commandInputPanel(c *ui.Context, activeID string) {
	t := c.Theme()
	ui.Column(c).Grow(1).FillWidth().Gap(6).Padding(8, 10, 8, 10).Radius(14).Background(t.Surface).
		Border(1, t.Border).Label(L("底栏面板")).Children(func() {
		area := ui.TextArea(c, &d.commandText).Grow(1).MinHeight(72).
			Placeholder(L("输入命令，Enter 发送，Shift+Enter 换行；加密变量发送时替换，输出显示 ***")).Label(L("命令输入框")).
			Font("monospace").FontSize(12).FillWidth()
		area.OnTextKey(func(k ui.TextKey) bool {
			if k.Key != ui.KeyEnter || k.Mods != 0 {
				return false
			}
			if d.sendCommandLine(k.Text(), activeID) {
				k.SetText("")
			}
			return true
		})
		area.PopoverMenu(d.commandBarMenu)

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, L("发送目标")).FontSize(10).TextColor(t.TextMuted)
			d.commandTargetSegmented(c)
			ui.Row(c).Grow(1)
			if primaryIconButton(c, iconPlay, L("发送")).Clicked() {
				d.sendCommandLine(d.commandText, activeID)
			}
		})
	})
}

func (d *desk) commandBlocksPanel(c *ui.Context, activeID string) {
	t := c.Theme()
	blocks := d.settings.CommandBlocks
	ui.Column(c).Grow(1).FillWidth().Gap(6).Padding(8, 10, 8, 10).Radius(14).Background(t.Surface).
		Border(1, t.Border).Label(L("底栏面板")).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, L("代码块")).FontSize(10).Bold().TextColor(t.TextMuted)
			if len(blocks) > 0 {
				ui.Text(c, fmt.Sprintf("%d", len(blocks))).FontSize(10).TextColor(t.TextMuted)
			}
			ui.Row(c).Grow(1)
			if len(blocks) == 0 {
				ui.Text(c, L("还没有代码块，点右侧加号添加")).FontSize(10).TextColor(t.TextMuted)
			}
			if iconButton(c, iconPlus, L("添加代码块")).Clicked() {
				d.openCommands()
			}
		})

		if len(blocks) > 0 {
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).Gap(4).Children(func() {
					for i := range blocks {
						b := blocks[i]
						row := ui.Row(c).FillWidth().Gap(9).AlignItems(ui.Center).Padding(7, 9, 7, 9).
							Background(t.SurfaceHover).Radius(8).Tooltip(b.Command).PopoverMenu(func(m *ui.Menu) {
							if m.Item(L("编辑代码块")).Chosen() {
								d.openCommandEdit(b.ID)
							}
							m.Separator()
							if m.Item(L("删除代码块")).Danger().Chosen() {
								d.deleteCommandBlock(b.ID)
							}
						}).Children(func() {
							ui.Icon(c, iconCode).Size(14, 14).TextColor(t.Accent)
							ui.Column(c).Gap(2).Grow(1).Children(func() {
								ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
									ui.Text(c, b.Name).FontSize(11).Bold().SingleLine()
									if _, interactive, err := parseInteractiveBlock(b.Command); err == nil && interactive {
										ui.Text(c, L("含动作")).FontSize(8).TextColor(t.Accent)
									}
								})
								ui.Text(c, b.Command).Font("monospace").FontSize(9).TextColor(t.TextMuted).SingleLine()
							})
						})
						if row.Hovered() {
							row.Background(t.Accent.Alpha(0.08))
						}
						if row.Clicked() {
							d.sendCommand(b.Command, activeID, false)
						}
					}
				})
			})
		}

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, L("发送目标")).FontSize(10).TextColor(t.TextMuted)
			d.commandTargetSegmented(c)
			ui.Row(c).Grow(1)
			ui.Text(c, L("点击执行；含动作的代码块只发送到当前激活窗口")).FontSize(9).TextColor(t.TextMuted)
		})
	})
}

func (d *desk) commandTargetSegmented(c *ui.Context) {
	index := 0
	if d.commandTarget == "all" {
		index = 1
	}
	seg := ui.Segmented(c, &index, L("激活窗口"), L("全部窗口")).Label(L("发送目标"))
	if !seg.Changed() {
		return
	}
	if index == 1 {
		d.setCommandTarget("all")
	} else {
		d.setCommandTarget("active")
	}
}

func (d *desk) toggleBottomPanel(panel string) {
	if d.bottomPanel == panel {
		d.bottomPanel = ""
		return
	}
	d.bottomPanel = panel
}

func (d *desk) commandDock(c *ui.Context, activeID string) {
	t := c.Theme()
	commandsActive := d.bottomPanel == bottomPanelCommands
	blocksActive := d.bottomPanel == bottomPanelBlocks
	expanded := d.bottomPanel != ""
	// The dock is a row of feature icons, right to left. The selected icon
	// owns the panel below it; opening one panel closes the other.
	barBG := ui.RGBA(14, 17, 22, 1)
	barEdge := ui.RGBA(40, 44, 50, 1)
	barHover := ui.RGBA(29, 34, 41, 1)
	iconFG := ui.RGBA(151, 157, 166, 1)
	iconHot := ui.RGBA(241, 243, 246, 1)
	activeBG := ui.RGBA(196, 167, 231, 0.14)
	activeFG := ui.RGBA(196, 167, 231, 1)

	dockButton := func(icon *ui.SVG, active bool, label, tip string, panel string) {
		var glyph ui.Element
		b := ui.Button(c, "").Label(label).Tooltip(tip).
			Size(24, 24).Padding(0).Radius(6).
			Background(barBG).Border(0, barBG).TextColor(iconFG).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			glyph = ui.Icon(c, icon).Size(18, 18).TextColor(iconFG)
		})
		if active {
			b.Background(activeBG)
			glyph.TextColor(activeFG)
		} else if b.Hovered() {
			b.Background(barHover)
			glyph.TextColor(iconHot)
		}
		if b.Clicked() {
			d.toggleBottomPanel(panel)
		}
	}

	dock := ui.Column(c).FillWidth().Radius(0, 0, 14, 14).Clip().Background(barBG)
	if expanded {
		dock.Height(d.dockAreaHeight())
	}
	dock.Children(func() {
		if expanded {
			var grip ui.Element
			handle := ui.Row(c).Height(10).FillWidth().Cursor(ui.CursorResizeNS).Justify(ui.Center).
				Label(L("调整底栏高度")).Tooltip(L("拖动调整底栏高度")).
				Children(func() {
					grip = ui.Row(c).Width(46).Height(3).Radius(2).Background(t.Border)
				})
			if handle.Hovered() {
				grip.Background(t.Accent.Alpha(0.55))
			}
			if _, dy, dragging := handle.Dragged(); dragging {
				h := d.dockAreaHeight() - dy
				if h < minDockHeight {
					h = minDockHeight
				}
				if h > maxDockHeight {
					h = maxDockHeight
				}
				d.dockHeight = h
			}
		}
		ui.Box(c).Height(1).FillWidth().Background(barEdge)
		ui.Row(c).Height(30).FillWidth().Padding(0, 6).Gap(3).AlignItems(ui.Center).Justify(ui.End).
			Label(L("终端工具栏")).Children(func() {
			blockLabel, blockTip := L("展开代码块"), L("展开已保存的代码块列表")
			if blocksActive {
				blockLabel, blockTip = L("收起代码块"), L("收起代码块列表")
			}
			dockButton(iconCode, blocksActive, blockLabel, blockTip, bottomPanelBlocks)

			commandLabel, commandTip := L("展开命令输入"), L("展开命令输入框")
			if commandsActive {
				commandLabel, commandTip = L("收起命令输入"), L("收起命令输入框")
			}
			dockButton(iconKeyboard, commandsActive, commandLabel, commandTip, bottomPanelCommands)
		})
		switch d.bottomPanel {
		case bottomPanelCommands:
			ui.Column(c).Grow(1).FillWidth().Padding(0, 6, 6, 6).Children(func() {
				d.commandInputPanel(c, activeID)
			})
		case bottomPanelBlocks:
			ui.Column(c).Grow(1).FillWidth().Padding(0, 6, 6, 6).Children(func() {
				d.commandBlocksPanel(c, activeID)
			})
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
	actions, interactive, err := parseInteractiveBlock(command)
	if err != nil {
		d.toastErr(err.Error())
		return false
	}
	if interactive {
		return d.startInteractiveBlock(actions, activeID, clearInput)
	}
	if hasUnescapedSecretRef(command) {
		return d.sendSecretCommand(command, activeID, clearInput)
	}
	return d.sendPlainCommand(unescapeBlockText(command), activeID, clearInput)
}

// writePlainCommand is the low-level one-shot command write used by both
// manual code-block sends and the login runner. Text pasted as a command
// keeps its internal newlines; only trailing line breaks are removed before
// the final Enter so a trailing blank line cannot execute twice.
func writePlainCommand(sh termWriter, command string) error {
	command = strings.TrimRight(command, "\r\n")
	if strings.TrimSpace(command) == "" {
		return nil
	}
	return sh.Write([]byte(command + "\r"))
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
		if err := writePlainCommand(ts.shell, command); err != nil {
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
	expanded, values, err := expandTerminalSecretCommand(d.app, command)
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
		if err := writePlainCommand(ts.shell, expanded); err != nil {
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
