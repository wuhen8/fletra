package ui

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
		m.Item(L("粘贴")).OnClick(func() {
			d.pasteTerminal(ts)
		})
		action = true
	} else {
		m.Item(L("连接终端")).OnClick(func() {
			d.openTerminalInSession(hostID, session)
		})
		action = true
	}
	if hasText || ts.sel.active {
		label := L("复制全部")
		if ts.sel.active {
			label = L("复制")
		}
		m.Item(label).OnClick(func() {
			d.copyTerminal(ts)
		})
		action = true
	}
	if hasText {
		m.Item(L("清屏")).OnClick(func() {
			d.clearTerminal(ts)
		})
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
	d.terminalViewMenu(m)
}

// terminalViewMenu adds the shared tab/tile view switch and, while tiles are
// showing, the synchronized-input toggle. A context menu runs outside the
// window's input observer, so each action must invalidate after changing only
// view state; otherwise the native menu closes without repainting the page.
func (d *desk) terminalViewMenu(m *ui.Menu) {
	view := d.currentTerminalView()
	m.Item(L("标签视图")).Checked(view == "tabs").OnClick(func() {
		d.setTerminalViewMode("tabs")
	})
	m.Item(L("平铺视图")).Checked(view == "tiles").OnClick(func() {
		d.setTerminalViewMode("tiles")
	})
	if d.terminalTilesActive() {
		m.Separator()
		m.Item(L("同步输入")).Checked(d.settings.SyncTerminalInput).OnClick(func() {
			d.toggleSyncTerminalInput()
		})
	}
}

// serialControlMenu exposes the physical lines that a serial console needs
// when a board is stuck. They live in the terminal context menu so the main
// toolbar stays focused on commands and code blocks.
func (d *desk) serialControlMenu(m *ui.Menu, sh *SerialShell) {
	dtr, rts := sh.ControlState()
	label := fmt.Sprintf(L("串口控制线（DTR %s / RTS %s）"), serialLineLevel(dtr), serialLineLevel(rts))
	m.Submenu(label, func(sm *ui.Menu) {
		sm.Item(L("DTR 置高")).OnClick(func() {
			d.setSerialControlLine(sh, serialport.LineDTR, true)
		})
		sm.Item(L("DTR 置低")).OnClick(func() {
			d.setSerialControlLine(sh, serialport.LineDTR, false)
		})
		sm.Separator()
		sm.Item(L("RTS 置高")).OnClick(func() {
			d.setSerialControlLine(sh, serialport.LineRTS, true)
		})
		sm.Item(L("RTS 置低")).OnClick(func() {
			d.setSerialControlLine(sh, serialport.LineRTS, false)
		})
	})
	m.Item(L("发送 Break（250 ms）")).OnClick(func() {
		if err := sh.SendBreak(defaultSerialBreak); err != nil {
			d.toastErr(fmt.Sprintf(L("发送 Break 失败：%v"), err))
		} else {
			d.toast(L("已发送 Break"))
		}
	})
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
	m.Item(L("命令发送到激活窗口")).Checked(d.commandTarget != "all").OnClick(func() {
		d.setCommandTarget("active")
	})
	m.Item(L("命令发送到所有打开终端")).Checked(d.commandTarget == "all").OnClick(func() {
		d.setCommandTarget("all")
	})
	m.Separator()
	m.Item(L("新建代码块…")).OnClick(func() {
		d.openCommands()
	})
}

// localTerminalMenuFor is the local terminal's context menu: clipboard,
// session and the same tab/tile view switch as remote terminals. Local
// terminals take part in tiles and synchronized input, so the menu must not
// pretend those choices are remote-only.
func (d *desk) localTerminalMenuFor(m *ui.Menu, ls *localSession) {
	if ls == nil || ls.Term == nil {
		return
	}
	ts := ls.Term
	running := d.localSessionRunning(ls)
	hasText := ts.hasText()
	action := false
	if running {
		m.Item(L("粘贴")).OnClick(func() {
			d.pasteTerminal(ts)
		})
		action = true
	}
	if hasText || ts.sel.active {
		label := L("复制全部")
		if ts.sel.active {
			label = L("复制")
		}
		m.Item(label).OnClick(func() {
			d.copyTerminal(ts)
		})
		action = true
	}
	if hasText {
		m.Item(L("清屏")).OnClick(func() {
			d.clearTerminal(ts)
		})
		action = true
	}
	if action {
		m.Separator()
	}
	if running {
		m.Item(L("重启")).OnClick(func() {
			d.restartLocalSession(ls.ID)
		})
	}
	m.Separator()
	if h, ok := d.localBoundHost(ls); ok {
		m.Item(L("SFTP 文件")).OnClick(func() {
			d.openSFTPWindow(h)
		})
		m.Item(L("主机概况")).OnClick(func() {
			d.sidePanel = sidePanelStats
			d.loadHostStats(h, true)
			d.invalidate()
		})
		m.Item(L("关闭临时连接")).OnClick(func() {
			d.clearLocalTarget(ls)
		})
	}
	m.Separator()
	d.terminalViewMenu(m)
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
			d.invalidate()
			return
		}
	} else {
		d.termViewMode = view
	}
	switch view {
	case "tiles":
		if (d.screen == screenHost || d.screen == screenLocal || d.screen == screenTerms) && len(d.terminalTabs()) > 1 {
			d.openTermsView()
		}
	case "tabs":
		if d.screen == screenTerms {
			if d.termFocus == "local" && d.currentLocal != "" {
				d.screen = screenLocal
			} else if d.current != "" {
				d.openHost(d.current)
			} else {
				d.goHome()
			}
		}
	}
	if !same {
		d.toast(L("终端视图：") + terminalViewLabel(view))
	}
	d.invalidate()
}

func (d *desk) toggleSyncTerminalInput() {
	on := !d.settings.SyncTerminalInput
	d.settings.SyncTerminalInput = on
	if !d.saveSettings(true) {
		d.settings.SyncTerminalInput = !on
		d.toastErr(L("保存同步输入设置失败：") + d.settingsErr)
		d.invalidate()
		return
	}
	if on {
		d.toast(L("同步输入已开启"))
	} else {
		d.toast(L("同步输入已关闭"))
	}
	d.invalidate()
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
