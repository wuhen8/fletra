package ui

import (
	"fmt"
	"strings"

	"github.com/wuhen8/fletra/internal/hostdisplay"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (d *desk) main() {
	ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		ui.Dynamic(func() {
			d.buildRegion(func() {
				d.ver.Get()
				d.headerVer.Get()
				d.mainTop()
			})
		})
		ui.Dynamic(func() {
			d.buildRegion(func() {
				d.pageVer.Get()
				d.mainPage()
			})
		})
	})
}

// mainTop is the header and tab strip, the part above the page. It follows
// the main version; the page below has a version of its own, so a change
// that only affects one of them does not rebuild the other.
func (d *desk) mainTop() {
	switch d.screen {
	case screenFlow, screenTask, screenBatch:
		d.mainHeader()
	}
	switch d.screen {
	case screenHost, screenTerms, screenLocal, screenBatch, screenSettings:
		if d.hasMainTabs() {
			d.tabBar()
		}
	}
}

func (d *desk) mainPage() {
	switch d.screen {
	case screenHost:
		d.hostView()
	case screenTerms:
		d.termsView()
	case screenFlow:
		d.flowView()
	case screenTask:
		d.taskView()
	case screenBatch:
		d.batchView()
	case screenLocal:
		d.localView()
	case screenSettings:
		d.settingsView()
	default:
		d.overviewView()
	}
}

func (d *desk) mainHeader() {
	title, subtitle := L("总览"), L("所有主机与运行状态")
	switch d.screen {
	case screenHost:
		if h, ok := d.host(d.current); ok {
			title = h.Name
			subtitle = hostdisplay.ProtocolLine(h) + " · " + statusText(d.status[h.ID])
			if h.Group != "" {
				subtitle += " · " + h.Group
			}
		}
	case screenTerms:
		title = L("全部主机")
		syncState := L("同步输入关闭")
		if d.settings.SyncTerminalInput {
			syncState = L("同步输入开启")
		}
		subtitle = fmt.Sprintf(L("%d 个已打开终端 · %s"), len(d.terminalTabs()), syncState)
	case screenFlow:
		if strings.TrimSpace(d.flowDraft.Name) != "" {
			title = d.flowDraft.Name
		} else {
			title = L("新建编排包")
		}
		subtitle = fmt.Sprintf(L("%s 脚本 · %d 个输入文件 · 被 %d 个任务引用"), flowScriptLabel(d.flowDraft.ScriptType), len(d.flowDraft.InputFiles), len(d.flowTasks(d.flowDraft.ID)))
	case screenTask:
		if strings.TrimSpace(d.taskDraft.Name) != "" {
			title = d.taskDraft.Name
		} else {
			title = L("新建任务")
		}
		flowName := L("未选择编排包")
		if f, ok := d.flowByID(d.taskDraft.FlowID); ok {
			flowName = f.Name
		}
		subtitle = fmt.Sprintf(L("%s · %d 台主机"), flowName, d.taskTargetCount(d.taskDraft))
	case screenBatch:
		title = L("批量操作")
		subtitle = fmt.Sprintf(L("已选择 %d 台主机"), len(d.selectedHosts()))
	case screenLocal:
		title = L("本地终端")
		subtitle = L("当前电脑")
		if ls := d.currentLocalSession(); ls != nil {
			title = ls.Title
			if ls.ShellPath != "" {
				subtitle = ls.ShellPath + L(" · 当前电脑")
			}
			if h, ok := d.localBoundHost(ls); ok {
				subtitle = L("临时 SSH") + " · " + hostdisplay.Login(h) + " · " + hostdisplay.ProtocolLine(h)
			}
		}
	case screenSettings:
		title = L("设置")
		subtitle = L("终端、连接、凭据与日志偏好")
	}

	ui.Row().Style(s.Padding(14, 22), s.Gap(12), s.Align(s.Center), s.Background(s.Palette.Background), s.BorderColor(s.Palette.
		Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		if d.screen != screenOverview && d.screen != screenFlow && d.screen != screenTask {
			iconButton(iconArrowLeft, L("返回总览")).OnClick(func() {
				d.goOverview()
			})
		}
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(title).Style(s.FontSize(20), s.FontWeight(s.Bold), s.SingleLine(true))
			ui.Text(subtitle).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
		if d.screen == screenTask {
			taskRunStateBadge(d, d.taskDraft)
		}

		if len(d.tabs) == 0 && d.screen != screenFlow && d.screen != screenTask {
			iconButton(iconTerminal, L("新建本地终端")).OnClick(func() {
				d.openLocalTerminal()
			})
		}

		switch d.screen {
		case screenOverview:
			labeledIconButton(iconSettings, L("设置")).OnClick(func() {
				d.openSettings()
			})
			primaryIconButton(iconPlus, L("新建主机")).OnClick(func() {
				d.openNewHost()
			})
		case screenHost:
			if h, ok := d.host(d.current); ok {
				labeledIconButton(iconEdit, L("编辑")).OnClick(func() {
					d.editHost(h)
				})
				labeledIconButton(iconTrash, L("删除")).OnClick(func() {
					d.confirmDeleteHost(h)
				})
			}
		case screenTerms:
			if h, ok := d.host(d.current); ok {
				labeledIconButton(iconActivity, L("主机概况")).OnClick(func() {
					d.openHost(h.ID)
					d.sidePanel = sidePanelStats
					d.loadHostStats(h, true)
				})
			}
		case screenFlow:
			labeledIconButton(iconCheck, L("保存")).OnClick(func() {
				d.saveFlowDraft(false)
			})
			labeledIconButton(iconDownload, L("导出")).OnClick(func() {
				d.exportCurrentFlow()
			})
			if d.flowDraft.ID != "" {
				primaryIconButton(iconPlay, L("创建任务")).OnClick(func() {
					d.newTaskForFlow(d.flowDraft.ID)
				})
				iconButton(iconTrash, L("删除编排")).OnClick(func() {
					d.deleteFlow(d.flowDraft.ID)
				})
			}
		case screenTask:
			if d.taskRunning {
				stop := labeledIconButton(iconStop, ternary(d.taskStopping, L("停止中…"), L("停止")))
				stop.Disabled(d.taskStopping)
				stop.OnClick(func() {
					d.stopTaskRun()
				})
			} else {
				labeledIconButton(iconCheck, L("保存")).OnClick(func() {
					d.saveTaskDraft(false)
				})
				primaryIconButton(iconPlay, L("运行任务")).OnClick(func() {
					d.startTaskRun()
				})
				if d.taskDraft.ID != "" {
					iconButton(iconTrash, L("删除任务")).OnClick(func() {
						d.deleteTask(d.taskDraft.ID)
					})
				}
			}
		case screenBatch:
			if d.batchRunning {
				ui.Button(L("停止")).OnClick(d.stopBatch).OnClick(func() {
				})
			} else {
				labeledIconButton(iconLayers, L("重新选择")).OnClick(func() {
					d.goOverview()
				})
			}
		case screenLocal:
			if ls := d.currentLocalSession(); ls != nil {
				if h, ok := d.localBoundHost(ls); ok {
					labeledIconButton(iconTransfer, L("SFTP")).OnClick(func() {
						d.sidePanel = sidePanelFiles
						d.resetFilePanelForHost(h.ID)
						if !d.tempTargetWaiting(h) && !d.filesLoaded {
							d.loadFiles(h.ID, d.filesDir)
						}
					})
					labeledIconButton(iconActivity, L("概况")).OnClick(func() {
						d.sidePanel = sidePanelStats
						d.loadHostStats(h, true)
					})
				}
				if d.localSessionRunning(ls) {
					labeledIconButton(iconRefresh, L("重启")).OnClick(func() {
						d.restartLocalSession(ls.ID)
					})
				} else {
					primaryIconButton(iconPlay, L("启动")).OnClick(func() {
						d.startLocalSession(ls)
					})
				}
			} else {
				primaryIconButton(iconPlay, L("新建")).OnClick(func() {
					d.openLocalTerminal()
				})
			}
		}
	})
}

func (d *desk) goOverview() {
	d.closeSelectPopups()
	d.rememberLastTerminal()
	d.section = "hosts"
	d.screen = screenOverview
	d.trimTerminalFrameCaches()
}

// rememberLastTerminal records the terminal tab being left so the app logo can
// bring the user straight back from the overview or settings. Non-terminal
// tabs such as settings are intentionally ignored.
func (d *desk) rememberLastTerminal() {
	i := d.tabIndex(d.activeTabID())
	if i < 0 {
		return
	}
	t := d.tabs[i]
	if (t.Kind == "host" || t.Kind == "local") && !t.Detached {
		d.lastTermTab = t.ID
	}
}

func (d *desk) lastTerminalTab() (workTab, bool) {
	if d.lastTermTab != "" {
		if i := d.tabIndex(d.lastTermTab); i >= 0 {
			t := d.tabs[i]
			if (t.Kind == "host" || t.Kind == "local") && !t.Detached {
				return t, true
			}
		}
	}
	for i := len(d.tabs) - 1; i >= 0; i-- {
		if t := d.tabs[i]; (t.Kind == "host" || t.Kind == "local") && !t.Detached {
			return t, true
		}
	}
	return workTab{}, false
}

func (d *desk) restoreLastTerminal() bool {
	t, ok := d.lastTerminalTab()
	if !ok {
		return false
	}
	d.activateTab(t)
	return true
}

// homeAction is a two-way home control: from the overview it returns to the
// last terminal tab; from that tab it goes back to the overview. From other
// pages (settings, tasks, flows) it jumps straight to the last terminal.
func (d *desk) homeAction() {
	t, ok := d.lastTerminalTab()
	if !ok {
		d.goOverview()
		return
	}
	if d.screen != screenOverview && d.activeTabID() == t.ID {
		d.goOverview()
		return
	}
	d.activateTab(t)
}

func (d *desk) homeTooltip() string {
	t, ok := d.lastTerminalTab()
	if !ok || (d.screen != screenOverview && d.activeTabID() == t.ID) {
		return L("返回总览")
	}
	return L("返回当前终端")
}

func (d *desk) fileConnKeyFor(session, hostID string) string {
	if tab := d.hostTabForSession(session); tab != nil && tab.HostID == hostID {
		return sessionConnKey(hostID, session)
	}
	return hostID
}

func (d *desk) resetFilePanelForHost(id string) {
	d.resetFilePanelForSession(d.sessionForHost(id), id)
}

func (d *desk) resetFilePanelForSession(session, id string) {
	if session == "" {
		session = id
	}
	if d.filesHost == id && d.filesSession == session {
		return
	}
	d.stashFilePanel()
	d.filesHost = id
	d.filesSession = session
	d.filesKey = d.fileConnKeyFor(session, id)
	d.filesLoaded = false
	d.filesLoading = false
	d.filesSeq++
	d.files = nil
	d.filesErr = ""
	d.fileAt = -1
	d.filesDir = ""
	d.filesPath = ""
	d.filesHome = ""
	d.filesParent = ""
	d.fileTable = listState{}
	if saved, ok := d.filePanels[session]; ok {
		d.filesLoaded = saved.Loaded
		d.filesDir = saved.Dir
		d.filesPath = saved.Dir
		d.filesHome = saved.Home
		d.filesParent = saved.Parent
		d.files = saved.Files
		d.filesErr = saved.Err
		d.fileAt = saved.At
		d.fileTable = saved.Table
	}
}
