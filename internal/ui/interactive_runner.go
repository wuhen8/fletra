package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/wuhen8/fletra/internal/ansitext"

	"github.com/wuhen8/fletra/internal/commandblock"
)

const terminalOutputTailLimit = 16 * 1024

// trackTerminalOutput keeps a short rolling copy of the visible output. An
// {{@expect}} step can then match a prompt that arrived just before the
// executor armed the wait, instead of racing the PTY read loop.
func (ts *termState) trackTerminalOutput(data []byte) {
	if len(data) == 0 {
		return
	}
	ts.outMu.Lock()
	defer ts.outMu.Unlock()
	ts.outTail = append(ts.outTail, data...)
	if len(ts.outTail) > terminalOutputTailLimit {
		ts.outTail = ts.outTail[len(ts.outTail)-terminalOutputTailLimit:]
	}
	if ts.waitCh != nil && terminalOutputContains(ts.outTail, ts.waitPattern) {
		close(ts.waitCh)
		ts.waitCh = nil
		ts.waitPattern = ""
		ts.outTail = nil
	}
}

func (ts *termState) clearOutputTail() {
	ts.outMu.Lock()
	ts.outTail = nil
	ts.waitCh = nil
	ts.waitPattern = ""
	ts.outMu.Unlock()
}

// waitForOutput waits for a case-insensitive substring in visible output.
// The timeout is an execution-side timer; nothing is sent to the remote host.
func (ts *termState) waitForOutput(pattern string, timeout time.Duration) bool {
	ts.outMu.Lock()
	if terminalOutputContains(ts.outTail, pattern) {
		ts.outTail = nil
		ts.outMu.Unlock()
		return true
	}
	ch := make(chan struct{})
	ts.waitCh = ch
	ts.waitPattern = pattern
	ts.outMu.Unlock()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ch:
		return true
	case <-timer.C:
		ts.outMu.Lock()
		if ts.waitCh == ch {
			ts.waitCh = nil
			ts.waitPattern = ""
			ts.outTail = nil
		}
		ts.outMu.Unlock()
		// Output can match exactly while the timer fires. Prefer the match.
		select {
		case <-ch:
			return true
		default:
			return false
		}
	}
}

func terminalOutputContains(data []byte, pattern string) bool {
	if pattern == "" {
		return true
	}
	clean := strings.ToLower(ansitext.Clean(data))
	return strings.Contains(clean, strings.ToLower(pattern))
}

func (d *desk) startInteractiveBlock(actions []commandblock.Action, activeID string, clearInput bool) bool {
	if d.blockRunBusy.Load() {
		d.toastErr(L("已有代码块正在执行，请等待结束"))
		return false
	}
	if d.commandTarget == "all" {
		d.toastErr(L("含动作的代码块只能发送到当前激活的终端，不能广播"))
		return false
	}
	if activeID == "" {
		activeID = d.activeTerminalID()
	}
	if activeID == "" {
		d.toastErr(L("当前没有激活的终端"))
		return false
	}
	ts := d.terminalState(activeID)
	if ts == nil || ts.shellWriter() == nil {
		d.toastErr(L("当前窗口没有已连接的终端"))
		return false
	}
	sh := ts.shellWriter()
	d.blockRunBusy.Store(true)
	if clearInput {
		d.commandText = ""
	}
	d.toast(L("含动作代码块执行中…"))
	go func() {
		defer d.recoverBackground("interactive_runner")
		defer d.blockRunBusy.Store(false)
		err := d.executeInteractiveBlock(ts, sh, actions)
		d.updateToast(func() {
			d.blockRunBusy.Store(false)
			if err != nil {
				d.toastErr(err.Error())
				return
			}
			d.toast(L("含动作代码块执行完成"))
		})
	}()
	return true
}

func (d *desk) executeInteractiveBlock(ts *termState, sh termWriter, actions []commandblock.Action) error {
	if sh == nil {
		return fmt.Errorf("%s", L("终端没有连接"))
	}
	ts.clearOutputTail()
	for i, action := range actions {
		if err := d.executeBlockAction(ts, sh, action); err != nil {
			return fmt.Errorf("%s", fmt.Sprintf(L("第 %d 步：%s"), i+1, err))
		}
	}
	return nil
}

// executeCodeBlockOnTerminal is the single entry point for running one saved
// code block on one terminal. A block whose text contains action placeholders
// runs step by step; a block with only command text is a one-shot command and
// gets an implicit Enter. Both are the same block format and share the same
// parser, so the login runner does not define a second "plain" kind.
func (d *desk) executeCodeBlockOnTerminal(ts *termState, sh termWriter, command string) error {
	actions, interactive, err := commandblock.Parse(command)
	if err != nil {
		return err
	}
	if interactive {
		return d.executeInteractiveBlock(ts, sh, actions)
	}
	return d.writeCodeBlockText(ts, sh, command)
}

func (d *desk) writeCodeBlockText(ts *termState, sh termWriter, command string) error {
	text := command
	if commandblock.HasUnescapedSecretRef(command) {
		expanded, values, err := commandblock.ExpandCommand(d.app.SecretVariableValue, command)
		if err != nil {
			return err
		}
		text = expanded
		if len(values) > 0 {
			ts.addSecretMasks(values)
		}
	} else {
		text = commandblock.UnescapeText(command)
	}
	return writePlainCommand(ts, sh, text)
}

func (d *desk) executeBlockAction(ts *termState, sh termWriter, action commandblock.Action) error {
	switch action.Kind {
	case commandblock.KindText:
		text, values, err := commandblock.ExpandText(d.app.SecretVariableValue, action.Text)
		if err != nil {
			return err
		}
		ts.addSecretMasks(values)
		if text == "" {
			return nil
		}
		if err := ts.pushInputSync(sh, []byte(text)); err != nil {
			return fmt.Errorf("%s%s", L("写入终端失败："), err.Error())
		}
		return nil
	case commandblock.KindSecret:
		value := d.app.SecretVariableValue(action.Secret)
		if value == "" {
			return fmt.Errorf(L("未找到加密变量：%s"), action.Secret)
		}
		if strings.ContainsAny(value, "\r\n") {
			return fmt.Errorf(L("加密变量「%s」包含换行，不能作为交互输入"), action.Secret)
		}
		ts.addSecretMasks([]string{value})
		if err := ts.pushInputSync(sh, []byte(value)); err != nil {
			return fmt.Errorf("%s%s", L("写入加密内容失败："), err.Error())
		}
		return nil
	case commandblock.KindEnter:
		if err := ts.pushInputSync(sh, []byte("\r")); err != nil {
			return fmt.Errorf("%s%s", L("发送回车失败："), err.Error())
		}
		return nil
	case commandblock.KindKey:
		if err := ts.pushInputSync(sh, action.Bytes); err != nil {
			return fmt.Errorf("%s%s", L("发送按键失败："), err.Error())
		}
		return nil
	case commandblock.KindWait:
		time.Sleep(action.Timeout)
		return nil
	case commandblock.KindExpect:
		if !ts.waitForOutput(action.Pattern, action.Timeout) {
			if action.Optional {
				return nil
			}
			return fmt.Errorf(L("等待输出「%s」超时（%s）"), action.Pattern, action.Timeout)
		}
		return nil
	}
	return fmt.Errorf(L("未知动作：%s"), action.Kind)
}
