package ui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// activeWork counts the things a quit would interrupt. A docked local terminal
// only counts when it has a foreground job; a shell sitting at its prompt may
// close without asking, like Terminal.app. A detached local shell still counts
// because closing the main window would destroy that window and its session.
type activeWork struct {
	Connections   int
	LocalCommands int
	Detached      int
	Editors       int
	Tasks         int
	Transfers     int
}

func (w activeWork) total() int {
	return w.Connections + w.LocalCommands + w.Detached + w.Editors + w.Tasks + w.Transfers
}

func (d *desk) activeWork() activeWork {
	var w activeWork
	for _, t := range d.tabs {
		switch t.Kind {
		case "host":
			if d.tabHasLiveTerminal(t) {
				w.Connections++
			}
		case "local":
			if d.localSessionCommandRunning(d.locals[t.HostID]) {
				w.LocalCommands++
			}
		}
	}
	for _, dw := range d.detachedTabs {
		if dw == nil || dw.Closing {
			continue
		}
		i := d.tabIndex(dw.TabID)
		if i < 0 {
			w.Detached++
			continue
		}
		t := d.tabs[i]
		switch t.Kind {
		case "local":
			// A detached local shell can be idle at its prompt; closing the
			// main window would still destroy its scrollback and session.
			if !d.localSessionCommandRunning(d.locals[t.HostID]) {
				w.Detached++
			}
		case "host":
			// Live host terminals are already counted as connections.
			if !d.tabHasLiveTerminal(t) {
				w.Detached++
			}
		default:
			w.Detached++
		}
	}
	if d.editor != nil {
		for _, ed := range d.editor.Tabs {
			if ed.State != nil && ed.State.Buffer.Modified() {
				w.Editors++
			}
		}
	}
	if d.taskRunning {
		w.Tasks++
	}
	if d.batchRunning {
		w.Tasks++
	}
	if d.transferRunning {
		w.Transfers = 1
	}
	return w
}

func (d *desk) hasActiveWork() bool {
	return d.activeWork().total() > 0
}

func (d *desk) quitPromptText(w activeWork) (string, string, string) {
	title := L("退出 Fletra？")
	message := L("还有正在使用的连接或运行中的任务。")
	var lines []string
	if w.Connections > 0 {
		lines = append(lines, fmt.Sprintf(L("%d 个连接正在使用"), w.Connections))
	}
	if w.LocalCommands > 0 {
		lines = append(lines, fmt.Sprintf(L("%d 个本地终端命令正在运行"), w.LocalCommands))
	}
	if w.Detached > 0 {
		lines = append(lines, fmt.Sprintf(L("%d 个终端在独立窗口"), w.Detached))
	}
	if w.Editors > 0 {
		lines = append(lines, fmt.Sprintf(L("%d 个文件有未保存修改"), w.Editors))
	}
	if w.Tasks > 0 {
		lines = append(lines, fmt.Sprintf(L("%d 个任务正在运行"), w.Tasks))
	}
	if w.Transfers > 0 {
		lines = append(lines, L("文件传输仍在进行"))
	}
	detail := L("未保存的工作可能会丢失。")
	if len(lines) > 0 {
		detail = strings.Join(lines, "\n") + "\n\n" + detail
	}
	return title, message, detail
}

// promptQuit asks once at a time. Callers run on the main thread and must
// prevent the close/quit first; the callback runs after the answer and may
// close the window or ask the application to quit.
func (d *desk) promptQuit(then func()) bool {
	return d.promptQuitFor(d.activeWork(), then)
}

// promptQuitFor opens the confirmation for work the caller already counted.
// It only changes state: native close events arrive outside the UI input path,
// so the caller at that boundary must ask for a frame with invalidate.
func (d *desk) promptQuitFor(work activeWork, then func()) bool {
	if !d.closePrompting.CompareAndSwap(false, true) {
		return false
	}
	title, message, detail := d.quitPromptText(work)
	if d.quitConfirm != nil {
		// Tests inject the answer so no window or event loop is needed.
		go func() {
			defer d.recoverBackground("ui_close")
			ok := d.quitConfirm(title, message, detail)
			d.closePrompting.Store(false)
			if ok && then != nil {
				then()
			}
		}()
		return true
	}
	d.quitModal = quitPromptState{
		Open:    true,
		Title:   title,
		Message: message,
		Detail:  detail,
		Then:    then,
	}
	return true
}

// quitModalView asks before the window or the app closes while work is active.
// It is part of the same modal family as the other dialogs, so quitting does
// not fall back to a native message box.
func (d *desk) quitModalView() {
	st := &d.quitModal
	if !st.Open {
		return
	}

	confirmed := alertCard(alertOptions{
		Open:         &st.Open,
		Width:        480,
		Title:        st.Title,
		Message:      st.Message,
		BadgeColor:   s.Palette.Danger,
		Danger:       true,
		CancelLabel:  L("取消"),
		ConfirmLabel: L("退出"),
		FocusCancel:  true,
		Body: func() {
			lines := strings.Split(st.Detail, "\n")
			last := -1
			for i, line := range lines {
				if strings.TrimSpace(line) != "" {
					last = i
				}
			}
			ui.Column().Style(s.Width(s.Fill), s.Padding(2, 10, 2, 10), s.Gap(8)).Children(func() {
				for i, line := range lines {
					line = strings.TrimSpace(line)
					if line == "" {
						continue
					}
					color := s.Palette.TextMuted
					if i == last {
						color = s.Palette.Danger
					}
					ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Align(s.Center)).Children(func() {
						// TODO(mygo 1.0): .Background(color.Alpha(0.85)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(5), s.Height(5), s.Radius(3), s.Background(color.Alpha(0.85)))
						ui.Text(line).Style(s.FontSize(12), s.TextColor(color), s.Grow(1))
					})
				}
			})
		},
	})
	if st.Open {
		return
	}
	d.closePrompting.Store(false)
	action := st.Then
	st.Then = nil
	if confirmed && action != nil {
		action()
	}
}

func (d *desk) shutdown() {
	d.shutdownOnce.Do(func() {
		d.shuttingDown = true
		d.closeAllLocalTerminals()
		d.win = nil
		if d.app != nil {
			d.app.Close()
		}
	})
}
