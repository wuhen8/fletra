package main

import (
	"errors"
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
	"github.com/wuhen8/fletra/internal/serialport"
)

// terminalOptionsMenuFor belongs to the terminal canvas. It carries the
// clipboard actions for that terminal as well as terminal-level view
// options; command-bar options live in the command input's context menu.
func (d *desk) terminalOptionsMenuFor(m *ui.Menu, hostID, session string) {
	if _, ok := d.host(hostID); !ok {
		return
	}
	if _, ok := d.terms[session]; !ok {
		session = d.sessionForHost(hostID)
	}
	ts := d.termForSession(session)
	hasText := ts.hasText()
	connected := ts.shellWriter() != nil
	action := false
	if connected {
		if m.Item(L("粘贴")).Chosen() {
			d.pasteTerminal(ts)
		}
		action = true
	} else {
		if m.Item(L("连接终端")).Chosen() {
			d.openTerminalInSession(hostID, session)
		}
		action = true
	}
	if hasText || ts.sel.active {
		label := L("复制全部")
		if ts.sel.active {
			label = L("复制")
		}
		if m.Item(label).Chosen() {
			d.copyTerminal(ts)
		}
		action = true
	}
	if hasText {
		if m.Item(L("清屏")).Chosen() {
			d.clearTerminal(ts)
		}
		action = true
	}
	if action {
		m.Separator()
	}
	if h, ok := d.host(hostID); ok && hostproto.NormalizeProtocol(h.Protocol) == ProtocolSerial {
		if ts := d.termForSession(session); ts != nil {
			if sh, ok := ts.shellWriter().(*SerialShell); ok && !sh.Closed() {
				d.serialControlMenu(m, sh)
			}
		}
	}
	view := d.currentTerminalView()
	if m.Item(L("标签视图")).Checked(view == "tabs").Chosen() {
		d.setTerminalViewMode("tabs")
	}
	if m.Item(L("平铺视图")).Checked(view == "tiles").Chosen() {
		d.setTerminalViewMode("tiles")
	}
	if d.terminalTilesActive() {
		m.Separator()
		if m.Item(L("同步输入")).Checked(d.settings.SyncTerminalInput).Chosen() {
			d.toggleSyncTerminalInput()
		}
	}
}

// serialControlMenu exposes the physical lines that a serial console needs
// when a board is stuck. They live in the terminal context menu so the main
// toolbar stays focused on commands and code blocks.
func (d *desk) serialControlMenu(m *ui.Menu, sh *SerialShell) {
	dtr, rts := sh.ControlState()
	label := fmt.Sprintf(L("串口控制线（DTR %s / RTS %s）"), serialLineLevel(dtr), serialLineLevel(rts))
	m.Submenu(label, func(sm *ui.Menu) {
		if sm.Item(L("DTR 置高")).Chosen() {
			d.setSerialControlLine(sh, serialport.LineDTR, true)
		}
		if sm.Item(L("DTR 置低")).Chosen() {
			d.setSerialControlLine(sh, serialport.LineDTR, false)
		}
		sm.Separator()
		if sm.Item(L("RTS 置高")).Chosen() {
			d.setSerialControlLine(sh, serialport.LineRTS, true)
		}
		if sm.Item(L("RTS 置低")).Chosen() {
			d.setSerialControlLine(sh, serialport.LineRTS, false)
		}
	})
	if m.Item(L("发送 Break（250 ms）")).Chosen() {
		if err := sh.SendBreak(defaultSerialBreak); err != nil {
			d.toastErr(fmt.Sprintf(L("发送 Break 失败：%v"), err))
		} else {
			d.toast(L("已发送 Break"))
		}
	}
}

func serialLineLevel(high bool) string {
	if high {
		return L("高")
	}
	return L("低")
}

func (d *desk) setSerialControlLine(sh *SerialShell, line serialport.ControlLine, asserted bool) {
	var err error
	switch line {
	case serialport.LineDTR:
		err = sh.SetDTR(asserted)
	case serialport.LineRTS:
		err = sh.SetRTS(asserted)
	default:
		err = errors.New(L("不支持的串口控制线"))
	}
	if err != nil {
		d.toastErr(fmt.Sprintf(L("设置串口控制线失败：%v"), err))
		return
	}
	name := "DTR"
	if line == serialport.LineRTS {
		name = "RTS"
	}
	if asserted {
		d.toast(fmt.Sprintf(L("%s 已置高"), name))
	} else {
		d.toast(fmt.Sprintf(L("%s 已置低"), name))
	}
}

// commandBarMenu belongs to the command input. It keeps the input's text
// editing actions together with command-specific options, so the terminal
// menu does not have to carry unrelated settings.
func (d *desk) commandBarMenu(m *ui.Menu) {
	m.EditItems()
	m.Separator()
	if m.Item(L("命令发送到激活窗口")).Checked(d.commandTarget != "all").Chosen() {
		d.setCommandTarget("active")
	}
	if m.Item(L("命令发送到所有打开终端")).Checked(d.commandTarget == "all").Chosen() {
		d.setCommandTarget("all")
	}
	m.Separator()
	if m.Item(L("新建代码块…")).Chosen() {
		d.openCommands()
	}
}

// localTerminalMenuFor is the local terminal's context menu: clipboard and
// session actions, with no remote-only view or sync options.
func (d *desk) localTerminalMenuFor(m *ui.Menu, ls *localSession) {
	if ls == nil || ls.Term == nil {
		return
	}
	ts := ls.Term
	running := d.localSessionRunning(ls)
	hasText := ts.hasText()
	action := false
	if running {
		if m.Item(L("粘贴")).Chosen() {
			d.pasteTerminal(ts)
		}
		action = true
	}
	if hasText || ts.sel.active {
		label := L("复制全部")
		if ts.sel.active {
			label = L("复制")
		}
		if m.Item(label).Chosen() {
			d.copyTerminal(ts)
		}
		action = true
	}
	if hasText {
		if m.Item(L("清屏")).Chosen() {
			d.clearTerminal(ts)
		}
		action = true
	}
	if action {
		m.Separator()
	}
	if running {
		if m.Item(L("重启")).Chosen() {
			d.restartLocalSession(ls.ID)
		}
	}
	m.Separator()
	if h, ok := d.localBoundHost(ls); ok {
		if m.Item(L("SFTP 文件")).Chosen() {
			d.sidePanel = sidePanelFiles
			d.resetFilePanelForHost(h.ID)
			if !d.tempTargetWaiting(h) && !d.filesLoaded {
				d.loadFiles(h.ID, d.filesDir)
			}
		}
		if m.Item(L("主机概况")).Chosen() {
			d.sidePanel = sidePanelStats
			d.loadHostStats(h, true)
		}
		if m.Item(L("关闭临时连接")).Chosen() {
			d.clearLocalTarget(ls)
		}
	}
}

func (d *desk) currentTerminalView() string {
	if d.screen == screenTerms {
		return "tiles"
	}
	return "tabs"
}

func (d *desk) setTerminalViewMode(view string) {
	view = normalizeTerminalView(view)
	same := normalizeTerminalView(d.settings.TerminalView) == view && d.termViewMode == view
	if !same {
		old := d.settings.TerminalView
		d.settings.TerminalView = view
		if !d.saveSettings(true) {
			d.settings.TerminalView = old
			d.toastErr(L("切换终端视图失败：") + d.settingsErr)
			return
		}
	} else {
		d.termViewMode = view
	}
	switch view {
	case "tiles":
		if (d.screen == screenHost || d.screen == screenTerms) && len(d.terminalTabs()) > 1 {
			d.openTermsView()
		}
	case "tabs":
		if d.screen == screenTerms {
			if d.termFocus == "local" && d.currentLocal != "" {
				d.screen = screenLocal
			} else if d.current != "" {
				d.openHost(d.current)
			} else {
				d.goOverview()
			}
		}
	}
	if !same {
		d.toast(L("终端视图：") + terminalViewLabel(view))
	}
}

func (d *desk) toggleSyncTerminalInput() {
	on := !d.settings.SyncTerminalInput
	d.settings.SyncTerminalInput = on
	if !d.saveSettings(true) {
		d.settings.SyncTerminalInput = !on
		d.toastErr(L("保存同步输入设置失败：") + d.settingsErr)
		return
	}
	if on {
		d.toast(L("同步输入已开启"))
	} else {
		d.toast(L("同步输入已关闭"))
	}
}

func (d *desk) setCommandTarget(target string) {
	if target == "all" {
		if d.commandTarget != "all" {
			d.commandTarget = "all"
			d.toast(L("命令将发送到所有打开终端"))
		}
		return
	}
	if d.commandTarget != "active" {
		d.commandTarget = "active"
		d.toast(L("命令将发送到激活窗口"))
	}
}
