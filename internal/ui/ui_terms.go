package ui

import (
	"fmt"
	"strings"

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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(tabs) == 0 {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
			// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(48), s.Height(48), s.Radius(24), s.Background(s.Palette.Accent.Alpha(0.1)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(iconLayers).Style(s.Width(24), s.Height(24), s.TextColor(s.Palette.Accent))
			})
			ui.Text(L("还没有已打开的终端")).Style(s.FontSize(15), s.FontWeight(s.Bold))
			ui.Text(L("打开主机或本地终端后，可以在这里平铺显示。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			ui.Button(L("返回总览")).OnClick(func() {
				d.goOverview()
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
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Padding(10, 12, 8, 12), s.Gap(8)).Children(func() {
		// TODO(mygo 1.0): .RowTracks is an attribute now: put s.Rows(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .ColumnTracks is an attribute now: put s.Columns(…) in the element's Style, given a signal or a function of the state
		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Gap(8)).ColumnTracks(gridTracks(cols)...).RowTracks(gridTracks(rows)...).Children(func() {
			for _, tab := range tabs {
				d.termTile(tab)
			}
		})
		d.commandDock(d.current)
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
	tile := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0), s.Radius(14), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(border), s.Overflow(s.Clip)).Children(func() {
		row := ui.Row().Style(s.Padding(5, 8), s.Gap(6), s.Align(s.Center), s.Background(s.Palette.SurfaceHover), s.Radius(13, 13, 0, 0)).Children(func() {
			statusDot(localStatusKeyFor(ls), 6)
			ui.Icon(iconTerminal).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Accent))
			ui.Text(ls.Title).Style(s.FontSize(11), s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1))
			// TODO(mygo 1.0): .TextColor(statusColor(localStatusKeyFor(ls))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(localStatusTextFor(ls)).Style(s.FontSize(10), s.TextColor(statusColor(localStatusKeyFor(ls))))
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if d.localSessionRunning(ls) && iconButton(iconRefresh, L("重启")).Clicked() {
				d.restartLocalSession(ls.ID)
			}
			iconButton(iconX, L("关闭终端")).OnClick(func() {
				d.requestCloseTabs([]workTab{tab})
			})
		})
		// TODO(mygo 1.0): this handler changes d.termFocus, d.currentLocal, ls.Term.wantFocus, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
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
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case ls.Err != "":
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Padding(10)).Children(func() {
					ui.Text(L("本地终端启动失败")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger))
					ui.Text(ls.Err).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.MaxLines(2)).Selectable()
					ui.Button(L("重试")).OnClick(func() {
						d.startLocalSession(ls)
					})
				})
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
					// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
					canvas.Focus()
					ls.Term.wantFocus = false
				}
			}
		})
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if tile.Hovered() && !focused {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		tile.BorderColor(s.Palette.Accent.Alpha(0.25))
	}
}

func (d *desk) termTile(tab workTab) {
	if tab.Kind == "local" {
		d.localTermTile(tab)
		return
	}

	h := hostSummaryOr(d, tab.HostID)
	ts := d.termForSession(tabSession(tab))
	st := d.status[tab.HostID]
	if ts.connecting.Load() {
		st = "connecting"
	}
	focused := d.termFocus != "local" && d.current == tab.HostID
	border := s.Palette.Border
	if focused {
		border = s.Palette.Accent.Alpha(0.55)
	}
	tile := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0), s.Radius(14), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(border), s.Overflow(s.Clip)).Children(func() {
		row := ui.Row().Style(s.Padding(5, 8), s.Gap(6), s.Align(s.Center), s.Background(s.Palette.SurfaceHover), s.Radius(13, 13, 0, 0)).Children(func() {
			statusDot(st, 6)
			ui.Text(h.Name).Style(s.FontSize(11), s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1))
			// TODO(mygo 1.0): .TextColor(statusColor(st)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(statusText(st)).Style(s.FontSize(10), s.TextColor(statusColor(st)))
			// TODO(mygo 1.0): this handler changes d.sidePanel, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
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
		// TODO(mygo 1.0): this handler changes d.termFocus, d.current, d.currentSession, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		row.OnClick(func() {
			d.termFocus = "host"
			d.current = tab.HostID
			d.currentSession = tabSession(tab)
			if ts := d.terms[tabSession(tab)]; ts != nil {
				ts.wantFocus = true
			}
		})
		ui.Column().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
				d.current = tab.HostID
				d.currentSession = tabSession(tab)
				d.termFocus = "host"
				if focused {
					d.termSearchBar(ts)
				}
				canvas := d.terminalCanvas(tab.HostID, tabSession(tab), ts, focused)
				if focused && ts.shellWriter() != nil && ts.wantFocus {
					// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
					canvas.Focus()
					ts.wantFocus = false
				}
			}
		})
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if tile.Hovered() && !focused {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		tile.BorderColor(s.Palette.Accent.Alpha(0.25))
	}
}

func (d *desk) terminalCanvas(hostID, session string, ts *termState, focused bool) ui.Element {
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
	// TODO(mygo 1.0): InputMethod is gone: el.TextInputClient(client), or el.TextClient(tc)
	// TODO(mygo 1.0): TextCaret is gone: the text client reports its caret (el.TextInputClient, el.TextClient)
	canvas := ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Cursor(s.CursorText), s.Background(terminalSurface)).Focusable().FocusRing(false).
		Label(L("主机终端 ") + hostSummaryOr(d, hostID).Name).
		TextCaret(ts.inputCaret()).InputMethod(!d.settings.TerminalDisableIME).
		Bind(&ts.handle).
		Draw(func(p *ui.Painter, r ui.Rect) {
			d.drawTerminalLocked(p, r, ts, ts.handle.Focused())
		}).
		OnClick(func() {
			d.termFocus = "host"
			d.current = hostID
			d.currentSession = session
			ts.handle.Focus()
		}).
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown {
				if ev.Button == 1 {
					if d.settings.RightClickPaste && ts.shellWriter() != nil {
						d.current = hostID
						d.currentSession = session
						ts.handle.Focus()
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
				ts.handle.Focus()
			}
			d.terminalInput(ts, ev)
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

func (d *desk) commandInputPanel(activeID string) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Gap(6), s.Padding(8, 10, 8, 10), s.Radius(14), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border)).Label(L("底栏面板")).Children(func() {
		// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep d.commandText in a *ui.Signal and pass it
		area := ui.TextArea(&d.commandText).
			Placeholder(L("输入命令，Enter 发送，Shift+Enter 换行；加密变量发送时替换，输出显示 ***")).Style(s.Grow(1), s.MinHeight(72), s.Font("monospace"), s.FontSize(12), s.Width(s.Fill)).Label(L("命令输入框"))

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
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(blocks) > 0 {
				ui.Textf("%d", len(blocks)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			}
			ui.Row().Style(s.Grow(1))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(blocks) == 0 {
				ui.Text(L("还没有代码块，点右侧加号添加")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			}
			iconButton(iconPlus, L("添加代码块")).OnClick(func() {
				d.openCommands()
			})
		})

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(blocks) > 0 {
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Gap(4)).Children(func() {
					for i := range blocks {
						b := blocks[i]
						row := ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Align(s.Center), s.Padding(7, 9, 7, 9), s.Background(s.Palette.
							SurfaceHover), s.Radius(8)).Tooltip(b.Command).PopoverMenu(func(m *ui.Menu) {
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
									if _, interactive, err := parseInteractiveBlock(b.Command); err == nil && interactive {
										ui.Text(L("含动作")).Style(s.FontSize(8), s.TextColor(s.Palette.Accent))
									}
								})
								ui.Text(b.Command).Style(s.Font("monospace"), s.FontSize(9), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
							})
						})
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if row.Hovered() {
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							row.Background(s.Palette.Accent.Alpha(0.08))
						}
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
	index := 0
	if d.commandTarget == "all" {
		index = 1
	}
	// TODO(mygo 1.0): ui.Segmented takes a signal in 1.0, not a pointer: keep index in a *ui.Signal and pass it
	seg := ui.Segmented(&index, L("激活窗口"), L("全部窗口")).Label(L("发送目标"))
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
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

func (d *desk) commandDock(activeID string) {
	commandsActive := d.bottomPanel == bottomPanelCommands
	blocksActive := d.bottomPanel == bottomPanelBlocks
	expanded := d.bottomPanel != ""
	// The dock is a row of feature icons, right to left. The selected icon
	// owns the panel below it; opening one panel closes the other.
	barBG := s.RGBA(14, 17, 22, 1)
	barEdge := s.RGBA(40, 44, 50, 1)
	barHover := s.RGBA(29, 34, 41, 1)
	iconFG := s.RGBA(151, 157, 166, 1)
	iconHot := s.RGBA(241, 243, 246, 1)
	activeBG := s.RGBA(196, 167, 231, 0.14)
	activeFG := s.RGBA(196, 167, 231, 1)

	dockButton := func(icon *ui.SVG, active bool, label, tip string, panel string) {
		var glyph ui.Element
		b := ui.Button("").Label(label).Tooltip(tip).
			Style(s.Width(24), s.Height(24), s.Padding(0), s.Radius(6), s.Background(barBG), s.BorderWidth(0), s.BorderColor(barBG), s.TextColor(iconFG), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			glyph = ui.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(iconFG))
		})
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if active {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(activeBG)
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			glyph.TextColor(activeFG)
		} else if b.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(barHover)
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			glyph.TextColor(iconHot)
		}
		b.OnClick(func() {
			d.toggleBottomPanel(panel)
		})
	}

	dock := ui.Column().Style(s.Width(s.Fill), s.Overflow(s.Clip), s.Background(barBG), s.Radius(0, 0, 14, 14))
	if expanded {
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		dock.Height(d.dockAreaHeight())
	}
	dock.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if expanded {
			var grip ui.Element
			handle := ui.Row().Style(s.Height(10), s.Width(s.Fill), s.Cursor(s.CursorResizeNS), s.Justify(s.Center)).
				Label(L("调整底栏高度")).Tooltip(L("拖动调整底栏高度")).
				Children(func() {
					grip = ui.Row().Style(s.Width(46), s.Height(3), s.Radius(2), s.Background(s.Palette.Border))
				})
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if handle.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				grip.Background(s.Palette.Accent.Alpha(0.55))
			}
			// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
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
		ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(barEdge))
		ui.Row().Style(s.Height(30), s.Width(s.Fill), s.Padding(0, 6), s.Gap(3), s.Align(s.Center), s.Justify(s.End)).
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
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch d.bottomPanel {
		case bottomPanelCommands:
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(0, 6, 6, 6)).Children(func() {
				d.commandInputPanel(activeID)
			})
		case bottomPanelBlocks:
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(0, 6, 6, 6)).Children(func() {
				d.commandBlocksPanel(activeID)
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
