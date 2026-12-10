package ui

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/localshell"
	"github.com/wuhen8/fletra/internal/localssh"
	"github.com/wuhen8/fletra/internal/term"
)

type localSession struct {
	ID        string
	Title     string
	HostID    string
	InputLine string
	// Control carries the OpenSSH control-master wrapper for this shell.
	Control    *localssh.Control
	ControlErr string
	Term       *termState
	Starting   bool
	Err        string
	Ended      string
	ShellPath  string
	ShellSpec  localshell.Choice
	Epoch      atomic.Uint64
	// startSettled lets windowless tests wait for the async shell startup
	// callback before they mutate or close the session.
	startSettled atomic.Bool
}

func (d *desk) currentLocalSession() *localSession {
	if d.currentLocal == "" {
		return nil
	}
	return d.locals[d.currentLocal]
}

func (d *desk) localSession(id string) *localSession {
	return d.locals[id]
}

func (d *desk) addLocalSession() *localSession {
	for {
		d.localSeq++
		if _, exists := d.locals[fmt.Sprintf("local:%d", d.localSeq)]; !exists {
			break
		}
	}
	id := fmt.Sprintf("local:%d", d.localSeq)
	title := L("本地终端")
	if d.localSeq > 1 {
		title = fmt.Sprintf(L("本地终端 %d"), d.localSeq)
	}
	spec := localshell.LocalShellSpecFor(d.settings.LocalShell)
	ls := &localSession{
		ID:        id,
		Title:     title,
		Term:      newTermState(normalizeTerminalScrollback(d.settings.TerminalScrollback)),
		ShellPath: spec.Path,
		ShellSpec: spec,
	}
	ls.Term.emu.SetLocal(true)
	d.bindTerm(ls.Term)
	d.locals[id] = ls
	return ls
}

func (d *desk) localSessionRunning(ls *localSession) bool {
	return ls != nil && ls.Term != nil && ls.Term.shellWriter() != nil
}

// localSessionCommandRunning tells a busy shell from one at its prompt. The
// latter can be closed without asking; a foreground command such as ssh, vim
// or top gets the same confirmation Terminal.app shows.
func (d *desk) localSessionCommandRunning(ls *localSession) bool {
	if !d.localSessionRunning(ls) {
		return false
	}
	if sh, ok := ls.Term.shellWriter().(*localshell.LocalShell); ok {
		return sh.ForegroundBusy()
	}
	// A non-PTY writer in tests or an adapter cannot tell us about its
	// foreground group; keep the cautious answer.
	return true
}

func (d *desk) localView() {
	ls := d.currentLocalSession()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if ls == nil {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(28), s.Gap(10), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(48), s.Height(48), s.Radius(24), s.Background(s.Palette.Accent.Alpha(0.1)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(iconTerminal).Style(s.Width(24), s.Height(24), s.TextColor(s.Palette.Accent))
			})
			ui.Text(L("打开本地终端")).Style(s.FontSize(15), s.FontWeight(s.Bold))
			ui.Text(L("在当前电脑启动交互式 Shell；输入 ssh 后，右侧会自动打开这次临时连接的 SFTP 与主机概况。")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			primaryIconButton(iconPlay, L("新建本地终端")).OnClick(func() {
				d.openLocalTerminal()
			})
		})
		return
	}

	ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if h, ok := d.localBoundHost(ls); ok && d.sidePanel != "" {
			d.dockedTerminalWorkspace(h, func() {
				ui.Column().Style(s.Height(s.Fill), s.Padding(0, 10, 10, 10)).Children(func() {
					d.localTerminalPane(ls)
				})
			})
		} else {
			ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Padding(0, 10, 10, 10)).Children(func() {
				d.localTerminalPane(ls)
			})
			if h, ok := d.localBoundHost(ls); ok {
				d.hostRail(h)
			}
		}
	})
}

func (d *desk) localTerminalPane(ls *localSession) {
	ts := ls.Term
	screenText := ""
	if ts != nil && ts.emu != nil {
		screenText = strings.TrimSpace(ts.emu.String())
	}
	running := d.localSessionRunning(ls)

	d.localToolbar(ls)
	d.termSearchBar(ts)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(2), s.Gap(0), s.Radius(16), s.Background(terminalSurface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.Overflow(s.Clip)).Label(L("终端区域")).Children(func() {
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case ls.Err != "":
				ui.Column().Style(s.Grow(1), s.Padding(28), s.Gap(10), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Row().Style(s.Width(44), s.Height(44), s.Radius(22), s.Background(terminalError.Alpha(0.12)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Icon(iconAlert).Style(s.Width(24), s.Height(24), s.TextColor(terminalError))
					})
					ui.Text(L("本地终端启动失败")).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(terminalInk))
					ui.Text(ls.Err).Style(s.FontSize(12), s.TextColor(terminalError), s.TextAlign(s.Center)).Selectable()
					ui.Row().Style(s.Gap(8)).Children(func() {
						primaryIconButton(iconRefresh, L("重试")).OnClick(func() {
							d.startLocalSession(ls)
						})
						ui.Button(L("返回总览")).OnClick(func() {
							d.goOverview()
						})
					})
				})
			case ls.Starting:
				ui.Column().Style(s.Grow(1), s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(L("正在启动本地 Shell…")).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(terminalInk))
					ui.Text(ls.ShellPath).Style(s.FontSize(11), s.TextColor(terminalMuted), s.SingleLine(true))
					ui.Spinner()
				})
			case !running && screenText == "":
				ui.Column().Style(s.Grow(1), s.Padding(20), s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Row().Style(s.Width(42), s.Height(42), s.Radius(21), s.Background(terminalAccent.Alpha(0.12)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Icon(iconTerminal).Style(s.Width(21), s.Height(21), s.TextColor(terminalAccent))
					})
					ui.Text(L("本地 Shell 已结束")).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(terminalInk))
					if ls.Ended != "" {
						ui.Text(ls.Ended).Style(s.FontSize(11), s.TextColor(terminalMuted), s.TextAlign(s.Center))
					}
					primaryIconButton(iconPlay, L("重新启动")).OnClick(func() {
						d.startLocalSession(ls)
					})
				})
			default:
				canvas := d.localTerminalCanvas(ls, ts, ts.handle.Focused())
				if running && !ts.search.active {
					if ts.wantFocus {
						ts.wantFocus = false
						ts.handle.Focus()
					}
					canvas.AutoFocus()
				}
			}
			d.commandDock(ls.ID)
		})
	})
}

func (d *desk) localTerminalCanvas(ls *localSession, ts *termState, focused bool) ui.Element {
	running := d.localSessionRunning(ls)
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
	// TODO(mygo 1.0): InputMethod is gone: el.TextInputClient(client), or el.TextClient(tc)
	// TODO(mygo 1.0): TextCaret is gone: the text client reports its caret (el.TextInputClient, el.TextClient)
	canvas := ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Cursor(s.CursorText), s.Background(terminalSurface)).Focusable().FocusRing(false).
		Label(L("本地终端 ") + filepathBase(ls.ShellPath)).
		TextCaret(ts.inputCaret()).InputMethod(!d.settings.TerminalDisableIME).
		Bind(&ts.handle).
		Draw(func(p *ui.Painter, r ui.Rect) {
			d.drawTerminalLocked(p, r, ts, ts.handle.Focused())
		}).
		OnClick(func() {
			d.termFocus = "local"
			d.currentLocal = ls.ID
			ts.handle.Focus()
		}).
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown {
				if ev.Button == 1 {
					if d.settings.RightClickPaste && running {
						ts.handle.Focus()
						d.pasteTerminal(ts)
						return true
					}
					return false
				}
				if ev.Button != 0 {
					return false
				}
				d.termFocus = "local"
				d.currentLocal = ls.ID
				ts.handle.Focus()
			}
			d.localTerminalInput(ls, ts, ev)
			return true
		})
	canvas.PopoverMenu(func(m *ui.Menu) { d.localTerminalMenuFor(m, ls) })
	return canvas
}

func (d *desk) localToolbar(ls *localSession) {
	h, bound := d.localBoundHost(ls)
	ui.Row().Style(s.Gap(7), s.Align(s.Center), s.Padding(0, 2, 0, 1)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !bound {
			ui.Icon(iconPlug).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
			hint := L("本地终端 · 输入 ssh 后自动打开右侧 SFTP，目标只保留到本次会话结束")
			if ls.ControlErr != "" {
				hint = ls.ControlErr
			}
			ui.Text(hint).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.SingleLine(true))
			return
		}
		ui.Icon(iconActivity).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Accent))
		ui.Text(L("临时 SSH")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		ui.Text(h.Name).Style(s.FontSize(12), s.FontWeight(s.Bold), s.SingleLine(true))
		ui.Textf("%s · %s:%d", valueOr(h.Username, L("默认用户")), h.Address, h.Port).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		ui.Row().Style(s.Grow(1))
		// TODO(mygo 1.0): this handler changes d.sidePanel, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		ui.Button(L("SFTP")).OnClick(func() {
			if d.sidePanel == sidePanelFiles {
				d.closeSidePanel()
			} else {
				d.sidePanel = sidePanelFiles
				d.resetFilePanelForHost(h.ID)
				if !d.tempTargetWaiting(h) && !d.filesLoaded {
					d.loadFiles(h.ID, d.filesDir)
				}
			}
		})
		ui.Button(L("主机概况")).OnClick(func() {
			if d.sidePanel == sidePanelStats {
				d.closeSidePanel()
			} else {
				d.sidePanel = sidePanelStats
				d.loadHostStats(h, true)
			}
		})
		ui.Button(L("关闭临时连接")).OnClick(func() {
			d.clearLocalTarget(ls)
		})
	})
}

func localStatusTextFor(ls *localSession) string {
	switch {
	case ls == nil:
		return L("未启动")
	case ls.Err != "":
		return L("启动失败")
	case ls.Starting:
		return L("正在启动")
	case ls.Term != nil && ls.Term.shellWriter() != nil:
		return L("运行中")
	case ls.Ended != "":
		return L("已结束")
	default:
		return L("未启动")
	}
}

func localStatusKeyFor(ls *localSession) string {
	switch {
	case ls == nil:
		return ""
	case ls.Err != "":
		return "error"
	case ls.Starting:
		return "connecting"
	case ls.Term != nil && ls.Term.shellWriter() != nil:
		return "connected"
	default:
		return ""
	}
}

// openLocalTerminal always creates a brand-new local shell and a matching tab.
func (d *desk) openLocalTerminal() {
	d.screen = screenLocal
	d.termFocus = "local"
	ls := d.addLocalSession()
	d.currentLocal = ls.ID
	d.lastTermTab = ls.ID
	d.ensureLocalTab(ls.ID, ls.Title)
	d.switchSidePanelTo(ls.ID)
	d.startLocalSession(ls)
}

func (d *desk) focusLocalSession(id string) {
	d.invalidateTerminalFrames()
	defer d.trimTerminalFrameCaches()
	if ls, ok := d.locals[id]; ok && ls != nil {
		d.switchSidePanelTo(id)
		d.lastTermTab = id
		d.screen = screenLocal
		d.termFocus = "local"
		d.currentLocal = id
		if ls.Term != nil {
			ls.Term.wantFocus = true
		}
		d.ensureLocalTab(id, ls.Title)
		d.syncLocalSidePanel(ls)
	}
}

// syncLocalSidePanel keeps the shared side panel consistent when local tabs
// switch temporary targets. A closed panel stays closed; an open one reloads
// the file list or stats for the target of this local shell.
func (d *desk) syncLocalSidePanel(ls *localSession) {
	h, ok := d.localBoundHost(ls)
	if !ok {
		d.closeSidePanel()
		return
	}
	switch d.sidePanel {
	case sidePanelFiles:
		d.resetFilePanelForHost(h.ID)
		if !d.tempTargetWaiting(h) && !d.filesLoaded {
			d.loadFiles(h.ID, d.filesDir)
		}
	case sidePanelStats:
		d.loadHostStats(h, true)
	}
}

func (d *desk) startLocalSession(ls *localSession) {
	if ls == nil || d.localSessionRunning(ls) || ls.Starting {
		return
	}
	d.lastTermTab = ls.ID
	d.clearLocalTarget(ls)
	if ls.Term == nil {
		ls.Term = newTermState(normalizeTerminalScrollback(d.settings.TerminalScrollback))
		ls.Term.emu.SetLocal(true)
		d.bindTerm(ls.Term)
	}
	ts := ls.Term
	d.screen = screenLocal
	d.termFocus = "local"
	d.currentLocal = ls.ID
	d.ensureLocalTab(ls.ID, ls.Title)
	ls.InputLine = ""
	ls.Epoch.Add(1)
	epoch := ls.Epoch.Load()
	ls.Starting = true
	ls.Err = ""
	ls.Ended = ""
	ls.ShellSpec = localshell.LocalShellSpecFor(d.settings.LocalShell)
	ls.ShellPath = ls.ShellSpec.Path
	ls.startSettled.Store(false)
	ts.wantFocus = true
	ts.reset()
	if ls.Control != nil {
		ls.Control.Cleanup()
	}
	control, controlErr := localssh.New()
	ls.Control = control
	ls.ControlErr = ""
	if controlErr != nil && runtime.GOOS == "windows" {
		ls.ControlErr = controlErr.Error()
	}
	go func() {
		defer d.recoverBackground("ui_local")
		defer ls.startSettled.Store(true)
		var extra []string
		if control != nil {
			extra = control.Env()
		}
		sh, err := localshell.StartLocalShellSpec(ls.ShellSpec, termCols, termRows, extra...)
		if err != nil {
			d.update(func() {
				defer ls.startSettled.Store(true)
				if epoch != ls.Epoch.Load() {
					return
				}
				ls.Starting = false
				ls.Err = err.Error()
			})
			return
		}

		backlog := sh.AttachOutput(func(data []byte) {
			if len(data) == 0 {
				return
			}
			data = ts.maskTerminalOutput(data)
			ts.trackTerminalOutput(data)
			if len(data) == 0 || !ts.accept(data) {
				return
			}
			dataCopy := append([]byte(nil), data...)
			d.update(func() {
				if epoch != ls.Epoch.Load() {
					return
				}
				if ts.emu != nil {
					ts.feed(dataCopy)
				}
			})
		})
		sh.SetClosed(func(reason string) {
			d.update(func() {
				defer ls.startSettled.Store(true)
				if epoch != ls.Epoch.Load() {
					return
				}
				d.clearLocalTarget(ls)
				if control != nil {
					control.Cleanup()
				}
				ts.clearShell()
				ls.Starting = false
				ls.Ended = reason
				if ts.emu != nil {
					if tail := ts.flushTerminalOutput(); len(tail) > 0 {
						ts.feed(tail)
					}
					ts.emu.WriteString(L("\r\n\x1b[38;5;203m[本地终端已结束] ") + reason + "\x1b[0m\r\n")
				}
			})
		})

		d.update(func() {
			defer ls.startSettled.Store(true)
			if epoch != ls.Epoch.Load() {
				sh.Close()
				return
			}
			if ts.emu == nil {
				ts.emu = term.NewEmulator(termCols, termRows)
				ts.startReplies()
			}
			if len(backlog) > 0 {
				ts.feed(backlog)
			}
			if pending := ts.begin(); len(pending) > 0 {
				ts.feed(pending)
			}
			ls.Starting = false
			if sh.Closed() {
				if ls.Ended == "" {
					ls.Ended = L("本地终端已结束")
				}
				return
			}
			ts.setShell(sh)
			ts.startReplies()
			ls.Err = ""
		})
	}()
}

func (d *desk) restartLocalSession(id string) {
	ls := d.locals[id]
	if ls == nil {
		return
	}
	d.closeLocalSession(id)
	ls.Ended = ""
	d.startLocalSession(ls)
}

func (d *desk) closeLocalSession(id string) {
	ls := d.locals[id]
	if ls == nil {
		return
	}
	d.clearLocalTarget(ls)
	if ls.Control != nil {
		ls.Control.Cleanup()
		ls.Control = nil
	}
	ls.Epoch.Add(1)
	if ts := ls.Term; ts != nil {
		if sh, ok := ts.shellWriter().(*localshell.LocalShell); ok {
			sh.Close()
		}
		ts.clearShell()
	}
	ls.Starting = false
	ls.Err = ""
	ls.Ended = L("本地终端已关闭")
}

// closeLocalTerminal closes the active session, kept for callers that act on
// the page rather than a specific tab.
func (d *desk) closeLocalTerminal() {
	if d.currentLocal != "" {
		d.closeLocalSession(d.currentLocal)
	}
}

func (d *desk) closeAllLocalTerminals() {
	// Tests run without a window, so d.update executes on the startup
	// goroutine instead of the UI thread. Let those callbacks finish before
	// closing, otherwise test teardown reads fields while they are written.
	if d.win == nil {
		deadline := time.Now().Add(2 * time.Second)
		for _, ls := range d.locals {
			for ls != nil && !ls.startSettled.Load() && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
		}
	}
	for id := range d.locals {
		d.closeLocalSession(id)
	}
	// Closing a tab must stay instant, but app shutdown has one last chance
	// to reap the child before the process exits. One shared deadline keeps
	// several local tabs from multiplying the wait.
	localshell.WaitLocalShells(time.Now().Add(400 * time.Millisecond))
}

func filepathBase(path string) string {
	if path == "" {
		return ""
	}
	return filepath.Base(path)
}
