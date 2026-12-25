package ui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
)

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

func (d *desk) toggleBottomPanel(panel string) {
	if d.bottomPanel == panel {
		d.bottomPanel = ""
		return
	}
	// A bottom list and the right-hand file/stats drawer are both working
	// surfaces; showing one folds the other so the terminal keeps its space.
	if d.sidePanel != "" {
		d.closeSidePanel()
	}
	d.bottomPanel = panel
}

// bottomDock is the thin terminal footer shared by every terminal surface.
// The bar keeps the original 24px buttons and 18px icons; trimming its row
// height and padding is what makes it shorter. Hosts, flows and tasks open
// their lists above it, SFTP and host stats open the right drawer, and
// settings opens its own native window.
func (d *desk) bottomDock() {
	activeID := d.activeTerminalID()
	expanded := d.bottomPanel != ""
	barBG := s.RGBA(14, 17, 22, 1)
	barEdge := s.RGBA(40, 44, 50, 1)
	barHover := s.RGBA(29, 34, 41, 1)
	iconFG := s.RGBA(151, 157, 166, 1)
	activeBG := s.RGBA(196, 167, 231, 0.14)
	activeFG := s.RGBA(196, 167, 231, 1)

	dockButton := func(icon *ui.SVG, active bool, label, tip string, onClick func()) {
		var glyph ui.Element
		b := ui.Button("").Label(label).Tooltip(tip)
		b = b.Style(s.Width(24), s.Height(24), s.Padding(0), s.Radius(6), s.Background(barBG), s.BorderWidth(0), s.BorderColor(barBG), s.TextColor(iconFG), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			glyph = ui.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(iconFG))
		})
		b.OnHover(func(in bool) { d.tipHold = in })
		if active {
			b.Style(s.Background(activeBG))
			glyph.Style(s.TextColor(activeFG))
		} else {
			b.Style(s.Hover(s.Background(barHover)))
		}
		b.OnClick(onClick)
	}

	dockAttrs := []s.Attr{s.Width(s.Fill), s.NoShrink(true), s.Overflow(s.Clip), s.Background(barBG), s.BorderColor(barEdge), s.BorderWidth(1, 0, 0, 0)}
	if expanded {
		dockAttrs = append(dockAttrs, s.Height(func() float32 {
			if d.dockHeightSig != nil {
				d.dockHeightSig.Get()
			}
			return d.dockAreaHeight()
		}))
	}
	dock := ui.Column().Style(dockAttrs...)
	dock.Children(func() {
		if expanded {
			var grip ui.Element
			handle := ui.Row().Style(s.Height(8), s.Width(s.Fill), s.Cursor(s.CursorResizeNS), s.Justify(s.Center)).
				Label(L("调整底栏高度")).Tooltip(L("拖动调整底栏高度")).
				Children(func() {
					grip = ui.Row().Style(s.Width(46), s.Height(3), s.Radius(2), s.Background(s.RGBA(74, 80, 90, 1)))
				})
			handle.Style(s.Hover(s.Background(s.RGBA(29, 34, 41, 0.8))))
			grip.Style(s.Hover(s.Background(activeFG)))
			handle.OnPointer(func(ev ui.PointerEvent) {
				switch ev.Kind {
				case ui.PointerPress:
					d.dockDragY = ev.Window.Y
					d.dockDragStartH = d.dockAreaHeight()
				case ui.PointerMove:
					if ev.Button != 0 {
						return
					}
					dy := ev.Window.Y - d.dockDragY
					h := d.dockDragStartH - dy
					if h < minDockHeight {
						h = minDockHeight
					}
					if h > maxDockHeight {
						h = maxDockHeight
					}
					if h == d.dockHeight {
						return
					}
					d.dockHeight = h
					if d.dockHeightSig != nil {
						d.dockHeightSig.Set(h)
					} else {
						d.invalidate()
					}
				}
			})
		}
		ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(barEdge))
		ui.Row().Style(s.Height(24), s.Width(s.Fill), s.Padding(0, 4), s.Gap(2), s.Align(s.Center)).
			Label(L("终端工具栏")).Children(func() {
			dockButton(iconServer, d.bottomPanel == bottomPanelHosts, L("主机"), L("展开主机列表"), func() {
				d.toggleBottomPanel(bottomPanelHosts)
				d.invalidate()
			})
			dockButton(iconLayers, d.bottomPanel == bottomPanelFlows, L("编排"), L("展开编排列表"), func() {
				d.toggleBottomPanel(bottomPanelFlows)
				d.invalidate()
			})
			dockButton(iconPlay, d.bottomPanel == bottomPanelTasks, L("任务"), L("展开任务列表"), func() {
				d.toggleBottomPanel(bottomPanelTasks)
				d.invalidate()
			})
			ui.Row().Style(s.Grow(1))
			dockButton(iconTransfer, d.sidePanel == sidePanelFiles, L("SFTP"), L("展开 SFTP 文件"), func() {
				d.toggleDockSidePanel(sidePanelFiles)
				d.invalidate()
			})
			dockButton(iconActivity, d.sidePanel == sidePanelStats, L("主机概况"), L("展开主机概况"), func() {
				d.toggleDockSidePanel(sidePanelStats)
				d.invalidate()
			})
			blockLabel, blockTip := L("展开代码块"), L("展开已保存的代码块列表")
			if d.bottomPanel == bottomPanelBlocks {
				blockLabel, blockTip = L("收起代码块"), L("收起代码块列表")
			}
			dockButton(iconCode, d.bottomPanel == bottomPanelBlocks, blockLabel, blockTip, func() {
				d.toggleBottomPanel(bottomPanelBlocks)
				d.invalidate()
			})
			commandLabel, commandTip := L("展开命令输入"), L("展开命令输入框")
			if d.bottomPanel == bottomPanelCommands {
				commandLabel, commandTip = L("收起命令输入"), L("收起命令输入框")
			}
			dockButton(iconKeyboard, d.bottomPanel == bottomPanelCommands, commandLabel, commandTip, func() {
				d.toggleBottomPanel(bottomPanelCommands)
				d.invalidate()
			})
			dockButton(iconSettings, d.toolWindowOpen(toolSettings), L("设置"), L("打开设置窗口"), func() {
				d.openSettings()
				d.invalidate()
			})
		})
		if expanded {
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(0, 6, 0, 6)).Children(func() {
				d.bottomDockPanel(activeID)
			})
		}
	})
}
func (d *desk) bottomDockPanel(activeID string) {
	switch d.bottomPanel {
	case bottomPanelCommands:
		d.commandInputPanel(activeID)
	case bottomPanelBlocks:
		d.commandBlocksPanel(activeID)
	case bottomPanelHosts:
		d.bottomHostsPanel()
	case bottomPanelFlows:
		d.bottomFlowsPanel()
	case bottomPanelTasks:
		d.bottomTasksPanel()
	}
}

func (d *desk) bottomPanelShell(label string) ui.Element {
	panel := ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(6), s.Padding(8, 10, 8, 8), s.Radius(12), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Label(label)
	return panel
}

func (d *desk) bottomPanelHeader(icon *ui.SVG, title string, count func(), extra func()) {
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Accent))
		ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold), s.SingleLine(true))
		if count != nil {
			ui.Dynamic(func() {
				d.navListVer.Get()
				count()
			})
		}
		if extra != nil {
			extra()
		}
	})
}

func (d *desk) bottomHostsPanel() {
	panel := d.bottomPanelShell(L("底栏面板"))
	panel.Children(func() {
		d.bottomPanelHeader(iconServer, L("主机"), func() {
			ui.Textf(L("%d 台"), len(d.hosts)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		}, func() {
			ui.Row().Style(s.Grow(1))
			d.searchField(&d.search).Placeholder(L("搜索名称、地址、分组")).Style(s.Height(27), s.Width(210)).Label(L("搜索主机")).OnChange(onBoundChange(func() {
				d.bumpNavList()
			}))
			labeledIconButton(iconLayers, L("批量操作")).OnClick(func() {
				if len(d.selectedHosts()) == 0 {
					d.toast(L("先在列表中按住 ⌘/Ctrl 点击选择主机"))
					return
				}
				d.openBatch(0)
			})
			if d.multiSelecting {
				ui.Button(L("清空")).OnClick(func() {
					d.clearHostSelection()
				})
				primaryIconButton(iconPlug, L("连接所选")).OnClick(func() {
					d.connectHosts(d.selectedIDs())
				})
			}
			primaryIconButton(iconPlus, L("新建主机")).OnClick(func() {
				d.openNewHost()
			})
		})
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			ui.Dynamic(func() {
				d.buildRegion(func() {
					d.navListVer.Get()
					d.bottomHostsList()
				})
			})
		})
	})
}

func (d *desk) bottomHostsList() {
	d.hostRects = map[string]ui.Rect{}
	d.groupRects = map[string]ui.Rect{}
	if len(d.hosts) == 0 {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).ContextMenu(func(m *ui.Menu) {
			m.Item(L("新建分组")).Icon(groupMenuNew).OnClick(func() {
				d.promptNewGroup(nil)
			})
			m.Item(L("新建连接")).Icon(groupMenuNewHost).OnClick(func() {
				d.openNewHostInGroup("")
			})
		}).Children(func() {
			d.emptyHosts()
		})
		return
	}
	rows := d.sideRows()
	if len(rows) == 0 {
		ui.Text(L("没有匹配的主机")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(8, 10))
		return
	}
	list := ui.List(rows, func(sr sideRow) string { return sr.key }, func(sr sideRow, _ ui.ListRow) {
		d.withViewLock(func() { d.sideRowView(sr) })
	}).RowLabel(func(sr sideRow) string { return sr.label }).
		TrackScroll(d.scrollState("bottom-hosts")).
		Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(0, 4, 0, 0))
	list.ContextMenu(func(m *ui.Menu) {
		m.Item(L("新建分组")).Icon(groupMenuNew).OnClick(func() {
			d.promptNewGroup(nil)
		})
		m.Item(L("新建连接")).Icon(groupMenuNewHost).OnClick(func() {
			d.openNewHostInGroup("")
		})
	})
	_ = list
}

func (d *desk) bottomFlowsPanel() {
	panel := d.bottomPanelShell(L("底栏面板"))
	panel.Children(func() {
		d.bottomPanelHeader(iconLayers, L("编排"), func() {
			ui.Textf(L("%d 个"), len(d.flows)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		}, func() {
			ui.Row().Style(s.Grow(1))
			d.searchField(&d.flowSearch).Placeholder(L("搜索编排名称、说明")).Style(s.Height(27), s.Width(210)).Label(L("搜索编排")).OnChange(onBoundChange(func() {
				d.bumpNavList()
			}))
			labeledIconButton(iconUpload, L("导入")).OnClick(func() {
				d.importFlowPackage()
			})
			primaryIconButton(iconPlus, L("新建编排")).OnClick(func() {
				d.newFlow()
			})
		})
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			ui.Dynamic(func() {
				d.buildRegion(func() {
					d.navListVer.Get()
					saved := d.filteredFlows()
					if len(saved) == 0 {
						ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
							ui.Text(L("还没有编排包")).Style(s.FontSize(13), s.FontWeight(s.Bold))
							ui.Text(ternary(strings.TrimSpace(d.flowSearch) != "", L("没有匹配的编排包"), L("点上方「新建编排」创建脚本、输入文件和结果路径"))).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
						})
						return
					}
					d.scrollPane("ui_bottom_dock.go:flows").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
						ui.Column().Style(s.Gap(3)).Children(func() {
							for i := range saved {
								d.bottomFlowRow(saved[i])
							}
						})
					})
				})
			})
		})
	})
}

func (d *desk) bottomFlowRow(o OrchestrationConfig) {
	used := len(d.flowTasks(o.ID))
	row := ui.Row().Style(s.Width(s.Fill), s.Padding(6, 9), s.Gap(8), s.Align(s.Center), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Palette.SurfaceHover))).Children(func() {
		ui.Icon(iconLayers).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Accent))
		ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
			ui.Text(o.Name).Style(s.FontSize(12), s.FontWeight(s.Bold), s.SingleLine(true))
			ui.Textf(L("%s · %d 个输入 · %d 个任务 · 更新于 %s"), flowScriptLabel(o.ScriptType), len(o.InputFiles), used, formatWhen(o.UpdatedAt)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
		ui.Text(L("打开")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
	})
	row.OnClick(func() {
		d.openFlow(o.ID)
	})
	row.ContextMenu(func(m *ui.Menu) {
		m.Item(L("打开编排包")).OnClick(func() {
			d.openFlow(o.ID)
		})
		m.Item(L("创建任务")).OnClick(func() {
			d.newTaskForFlow(o.ID)
		})
		m.Item(L("导出编排包")).OnClick(func() {
			d.exportFlowByID(o.ID)
		})
		m.Separator()
		m.Item(L("删除编排包")).OnClick(func() {
			d.deleteFlow(o.ID)
		})
	})
}

func (d *desk) bottomTasksPanel() {
	panel := d.bottomPanelShell(L("底栏面板"))
	panel.Children(func() {
		d.bottomPanelHeader(iconPlay, L("任务"), func() {
			ui.Textf(L("%d 个"), len(d.tasks)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		}, func() {
			ui.Row().Style(s.Grow(1))
			d.searchField(&d.taskSearch).Placeholder(L("搜索任务、编排包、分组")).Style(s.Height(27), s.Width(210)).Label(L("搜索任务")).OnChange(onBoundChange(func() {
				d.bumpNavList()
			}))
			primaryIconButton(iconPlus, L("新建任务")).OnClick(func() {
				d.newTask()
			})
		})
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			ui.Dynamic(func() {
				d.buildRegion(func() {
					d.navListVer.Get()
					d.taskRunVer.Get()
					saved := d.filteredTasks()
					if len(saved) == 0 {
						ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
							ui.Text(L("还没有任务")).Style(s.FontSize(13), s.FontWeight(s.Bold))
							ui.Text(ternary(strings.TrimSpace(d.taskSearch) != "", L("没有匹配的任务"), L("点上方「新建任务」选择编排包和主机"))).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
						})
						return
					}
					d.scrollPane("ui_bottom_dock.go:tasks").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
						ui.Column().Style(s.Gap(3)).Children(func() {
							for i := range saved {
								d.bottomTaskRow(saved[i])
							}
						})
					})
				})
			})
		})
	})
}

func (d *desk) bottomTaskRow(task TaskConfig) {
	flowName := L("编排包已删除")
	if f, ok := d.taskFlow(task); ok {
		flowName = f.Name
	}
	statusKey, statusLabel := d.taskRunState(task)
	lastRun := taskLastRunText(task)
	if d.taskRunning && task.ID == d.currentTask {
		lastRun = fmt.Sprintf(L("正在运行 · %d / %d 台"), d.taskDone, d.taskTotal)
	}
	targets := d.taskTargetCount(task)
	row := ui.Row().Style(s.Width(s.Fill), s.Padding(6, 9), s.Gap(8), s.Align(s.Center), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Palette.SurfaceHover))).Children(func() {
		if statusKey == "idle" {
			ui.Icon(iconPlay).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
		} else {
			statusDot(statusKey, 7)
		}
		ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(task.Name).Style(s.FontSize(12), s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1))
				if statusKey != "idle" {
					ui.Text(statusLabel).Style(s.FontSize(9), s.TextColor(taskRunStateColor(statusKey)), s.SingleLine(true))
				}
			})
			ui.Textf(L("%s · %d 台 · %s"), flowName, targets, lastRun).Style(s.FontSize(10), s.TextColor(ternary(d.taskRunning && task.ID == d.currentTask, s.Palette.Warning, s.Palette.TextMuted)), s.SingleLine(true))
		})
		iconButton(iconPlay, L("运行一次")).OnClick(func() {
			if d.taskRunning {
				d.toastErr(L("任务正在运行，请先停止或等待完成"))
				return
			}
			d.openTask(task.ID)
			d.startTaskRun()
		})
	})
	row.OnClick(func() {
		d.openTask(task.ID)
	})
	row.ContextMenu(func(m *ui.Menu) {
		m.Item(L("打开任务")).OnClick(func() {
			d.openTask(task.ID)
		})
		m.Item(L("运行一次")).OnClick(func() {
			if d.taskRunning {
				d.toastErr(L("任务正在运行，请先停止或等待完成"))
				return
			}
			d.openTask(task.ID)
			d.startTaskRun()
		})
		m.Separator()
		m.Item(L("删除任务")).OnClick(func() {
			d.deleteTask(task.ID)
		})
	})
}

func (d *desk) activeHostForTools() (HostSummary, bool) {
	switch d.screen {
	case screenHost:
		return d.host(d.current)
	case screenLocal:
		if ls := d.currentLocalSession(); ls != nil {
			return d.localBoundHost(ls)
		}
	case screenTerms:
		if d.termFocus == "local" {
			if ls := d.locals[d.currentLocal]; ls != nil {
				return d.localBoundHost(ls)
			}
		}
		return d.host(d.current)
	}
	return HostSummary{}, false
}

func (d *desk) toggleDockSidePanel(panel string) {
	if d.sidePanel == panel {
		d.closeSidePanel()
		return
	}
	h, ok := d.activeHostForTools()
	if !ok {
		d.toast(L("请先连接一台主机，再打开 SFTP 或主机概况"))
		return
	}
	if panel == sidePanelFiles && hostproto.IsAgent(h.Protocol) {
		d.toast(L("Agent 主机不支持 SFTP；请使用 SSH 主机。"))
		return
	}
	if d.screen == screenTerms {
		d.openHost(h.ID)
	}
	d.bottomPanel = ""
	d.sidePanel = panel
	if d.sidePanelTab != "" {
		if d.sidePanelByTab == nil {
			d.sidePanelByTab = map[string]string{}
		}
		d.sidePanelByTab[d.sidePanelTab] = panel
	}
	switch panel {
	case sidePanelFiles:
		d.resetFilePanelForHost(h.ID)
		if !d.tempTargetWaiting(h) && !d.filesLoaded {
			d.loadFiles(h.ID, d.filesDir)
		}
	case sidePanelStats:
		if hostproto.IsSSH(h.Protocol) {
			d.loadHostStats(h, true)
		}
	}
}
