package ui

import (
	"fmt"
	"strings"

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
		ui.Dynamic(func() {
			d.buildRegion(func() {
				d.ver.Get()
				if isTerminalScreen(d.screen) {
					d.bottomDock()
				}
			})
		})
	})
}

func isTerminalScreen(screen string) bool {
	return screen == screenHost || screen == screenTerms || screen == screenLocal
}

// mainTop is the part above the terminal. Like Terminal.app, a single tab
// has no tab strip at all; only the second tab brings the strip back. The
// old page header is kept for the batch screen and the headless fallbacks
// used by tests.
func (d *desk) mainTop() {
	switch d.screen {
	case screenFlow, screenTask, screenSettings, screenBatch:
		d.mainHeader()
	}
	if (isTerminalScreen(d.screen) || d.screen == screenBatch) && len(d.mainTabs()) > 1 {
		d.tabBar()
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
	case screenSettings:
		d.settingsView()
	default:
		d.localView()
	}
}

func (d *desk) flowHeaderActions() {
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
}

func (d *desk) taskHeaderActions() {
	if d.taskRunning {
		stop := labeledIconButton(iconStop, ternary(d.taskStopping, L("停止中…"), L("停止")))
		stop.Disabled(d.taskStopping)
		stop.OnClick(func() {
			d.stopTaskRun()
		})
		return
	}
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

func (d *desk) mainHeader() {
	title, subtitle := L("Fletra"), L("终端与主机工作台")
	switch d.screen {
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
	case screenSettings:
		title = L("设置")
		subtitle = L("终端、连接、凭据与日志偏好")
	}

	ui.Row().Style(s.Padding(14, 22), s.Gap(12), s.Align(s.Center), s.Background(s.Palette.Background), s.BorderColor(s.Palette.
		Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		if d.screen == screenBatch {
			iconButton(iconArrowLeft, L("返回终端")).OnClick(func() {
				d.goHome()
			})
		}
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(title).Style(s.FontSize(20), s.FontWeight(s.Bold), s.SingleLine(true))
			ui.Text(subtitle).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
		switch d.screen {
		case screenFlow:
			d.flowHeaderActions()
		case screenTask:
			ui.Dynamic(func() {
				d.taskRunVer.Get()
				taskRunStateBadge(d, d.taskDraft)
			})
			d.taskHeaderActions()
		case screenBatch:
			if d.batchRunning {
				ui.Button(L("停止")).OnClick(d.stopBatch)
			} else {
				labeledIconButton(iconLayers, L("重新选择")).OnClick(func() {
					d.goHome()
					d.toggleBottomPanel(bottomPanelHosts)
				})
			}
		}
	})
}

// goHome returns to the active terminal. There is no overview page any more:
// if no terminal tab exists yet in a real window, a local terminal is created;
// headless tests land on the empty local workspace.
func (d *desk) goHome() {
	d.closeSelectPopups()
	d.rememberLastTerminal()
	d.trimTerminalFrameCaches()
	if t, ok := d.lastTerminalTab(); ok {
		d.activateTab(t)
		return
	}
	if d.useToolWindows() {
		d.openLocalTerminal()
		return
	}
	d.screen = screenLocal
	d.currentLocal = ""
	d.bottomPanel = ""
	d.bumpView()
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
	if saved, ok := d.filePanels[session]; ok {
		d.filesLoaded = saved.Loaded
		d.filesDir = saved.Dir
		d.filesPath = saved.Dir
		d.filesHome = saved.Home
		d.filesParent = saved.Parent
		d.files = saved.Files
		d.filesErr = saved.Err
		d.fileAt = saved.At
	}
}
