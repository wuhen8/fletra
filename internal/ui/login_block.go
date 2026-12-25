package ui

import (
	"strings"

	"github.com/wuhen8/fletra/internal/hostproto"
)

// runLoginBlock runs the host's selected command block once, immediately
// after a new SSH shell is attached. It deliberately writes to the one
// session that just connected instead of going through sendCommand, whose
// "all terminals" mode could broadcast the command to unrelated hosts.
func (d *desk) runLoginBlock(hostID string, ts *termState, sh termWriter) {
	h, ok := d.host(hostID)
	if !ok || !hostproto.IsSSH(h.Protocol) || strings.TrimSpace(h.LoginBlockID) == "" || ts == nil || sh == nil {
		return
	}
	var block *CommandBlock
	blocks := d.app.Store.Settings().CommandBlocks
	for i := range blocks {
		if blocks[i].ID == h.LoginBlockID {
			block = &blocks[i]
			break
		}
	}
	if block == nil {
		d.toastErr(L("登录后执行的代码块不存在，请在主机设置中重新选择"))
		return
	}
	command := block.Command
	if d.blockRunBusy.Load() {
		d.toastErr(L("已有代码块正在执行，登录后代码块已跳过"))
		return
	}
	d.blockRunBusy.Store(true)
	go func() {
		defer d.recoverBackground("login_block")
		defer d.blockRunBusy.Store(false)
		err := d.executeCodeBlockOnTerminal(ts, sh, command)
		d.updateToast(func() {
			d.blockRunBusy.Store(false)
			if err != nil {
				d.loginBlockError(ts, err.Error())
				d.requestTerminalFrame(ts)
			}
		})
	}()
}

func (d *desk) loginBlockError(ts *termState, message string) {
	if ts != nil && ts.emu != nil {
		ts.emu.WriteString("\r\n\x1b[38;5;203m[登录后代码块失败] " + message + "\x1b[0m\r\n")
	}
	d.toastErr(L("登录后代码块失败：") + message)
}
