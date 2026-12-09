package ui

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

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

func (d *desk) localRunning() bool {
	return d.localSessionRunning(d.currentLocalSession())
}

func (d *desk) localView(c *ui.Context) {
	t := c.Theme()
	ls := d.currentLocalSession()
	if ls == nil {
		ui.Column(c).Fill().Padding(28).Gap(10).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Row(c).Size(48, 48).Radius(24).Background(t.Accent.Alpha(0.1)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, iconTerminal).Size(24, 24).TextColor(t.Accent)
			})
			ui.Text(c, L("打开本地终端")).FontSize(15).Bold()
			ui.Text(c, L("在当前电脑启动交互式 Shell；输入 ssh 后，右侧会自动打开这次临时连接的 SFTP 与主机概况。")).FontSize(12).TextColor(t.TextMuted)
			if primaryIconButton(c, iconPlay, L("新建本地终端")).Clicked() {
				d.openLocalTerminal()
			}
		})
		return
	}

	ui.Row(c).Grow(1).FillWidth().FillHeight().Children(func() {
		if h, ok := d.localBoundHost(ls); ok && d.sidePanel != "" {
			d.dockedTerminalWorkspace(c, h, func() {
				ui.Column(c).FillHeight().Padding(0, 10, 10, 10).Children(func() {
					d.localTerminalPane(c, ls)
				})
			})
		} else {
			ui.Column(c).Grow(1).FillHeight().Padding(0, 10, 10, 10).Children(func() {
				d.localTerminalPane(c, ls)
			})
			if h, ok := d.localBoundHost(ls); ok {
				d.hostRail(c, h)
			}
		}
	})
}

func (d *desk) localTerminalPane(c *ui.Context, ls *localSession) {
	t := c.Theme()
	ts := ls.Term
	screenText := ""
	if ts != nil && ts.emu != nil {
		screenText = strings.TrimSpace(ts.emu.String())
	}
	running := d.localSessionRunning(ls)

	d.localToolbar(c, ls)
	d.termSearchBar(c, ts)
	ui.Column(c).Fill().Gap(8).Children(func() {
		ui.Column(c).Fill().Padding(2).Gap(0).Radius(16).Background(terminalSurface).
			Border(1, t.Border).Clip().Label(L("终端区域")).Children(func() {
			switch {
			case ls.Err != "":
				ui.Column(c).Grow(1).Padding(28).Gap(10).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Row(c).Size(44, 44).Radius(22).Background(terminalError.Alpha(0.12)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Icon(c, iconAlert).Size(24, 24).TextColor(terminalError)
					})
					ui.Text(c, L("本地终端启动失败")).FontSize(14).Bold().TextColor(terminalInk)
					ui.Text(c, ls.Err).FontSize(12).TextColor(terminalError).TextAlign(ui.Center).Selectable()
					ui.Row(c).Gap(8).Children(func() {
						if primaryIconButton(c, iconRefresh, L("重试")).Clicked() {
							d.startLocalSession(ls)
						}
						if ui.Button(c, L("返回总览")).Clicked() {
							d.goOverview()
						}
					})
				})
			case ls.Starting:
				ui.Column(c).Grow(1).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Text(c, L("正在启动本地 Shell…")).FontSize(13).Bold().TextColor(terminalInk)
					ui.Text(c, ls.ShellPath).FontSize(11).TextColor(terminalMuted).SingleLine()
					ui.Spinner(c)
				})
			case !running && screenText == "":
				ui.Column(c).Grow(1).Padding(20).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Row(c).Size(42, 42).Radius(21).Background(terminalAccent.Alpha(0.12)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Icon(c, iconTerminal).Size(21, 21).TextColor(terminalAccent)
					})
					ui.Text(c, L("本地 Shell 已结束")).FontSize(13).Bold().TextColor(terminalInk)
					if ls.Ended != "" {
						ui.Text(c, ls.Ended).FontSize(11).TextColor(terminalMuted).TextAlign(ui.Center)
					}
					if primaryIconButton(c, iconPlay, L("重新启动")).Clicked() {
						d.startLocalSession(ls)
					}
				})
			default:
				canvas := d.localTerminalCanvas(c, ls, ts, ts.handle.Focused(c))
				if running && !ts.search.active {
					if ts.wantFocus {
						ts.wantFocus = false
						ts.handle.Focus(c)
					}
					canvas.AutoFocus()
				}
			}
			d.commandDock(c, ls.ID)
		})
	})
}

func (d *desk) localTerminalCanvas(c *ui.Context, ls *localSession, ts *termState, focused bool) ui.Element {
	running := d.localSessionRunning(ls)
	canvas := ui.Box(c).Grow(1).FillWidth().FillHeight().Focusable().FocusRing(false).
		Label(L("本地终端 ") + filepathBase(ls.ShellPath)).Cursor(ui.CursorText).
		TextCaret(ts.inputCaret()).InputMethod(!d.settings.TerminalDisableIME).
		Bind(&ts.handle).
		Background(terminalSurface).
		Draw(func(p *ui.Painter, r ui.Rect) {
			d.drawTerminalLocked(p, r, ts, ts.handle.Focused(c))
		}).
		OnClick(func() {
			d.termFocus = "local"
			d.currentLocal = ls.ID
			ts.handle.Focus(c)
		}).
		HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown {
				if ev.Button == 1 {
					if d.settings.RightClickPaste && running {
						ts.handle.Focus(c)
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
				ts.handle.Focus(c)
			}
			d.localTerminalInput(c, ls, ts, ev)
			return true
		})
	canvas.PopoverMenu(func(m *ui.Menu) { d.localTerminalMenuFor(m, ls) })
	return canvas
}

func (d *desk) localToolbar(c *ui.Context, ls *localSession) {
	t := c.Theme()
	h, bound := d.localBoundHost(ls)
	ui.Row(c).Gap(7).AlignItems(ui.Center).Padding(0, 2, 0, 1).Children(func() {
		if !bound {
			ui.Icon(c, iconPlug).Size(14, 14).TextColor(t.TextMuted)
			hint := L("本地终端 · 输入 ssh 后自动打开右侧 SFTP，目标只保留到本次会话结束")
			if ls.ControlErr != "" {
				hint = ls.ControlErr
			}
			ui.Text(c, hint).FontSize(11).TextColor(t.TextMuted).Grow(1).SingleLine()
			return
		}
		ui.Icon(c, iconActivity).Size(14, 14).TextColor(t.Accent)
		ui.Text(c, L("临时 SSH")).FontSize(10).TextColor(t.TextMuted)
		ui.Text(c, h.Name).FontSize(12).Bold().SingleLine()
		ui.Text(c, fmt.Sprintf("%s · %s:%d", valueOr(h.Username, L("默认用户")), h.Address, h.Port)).FontSize(10).TextColor(t.TextMuted).SingleLine()
		ui.Row(c).Grow(1)
		if ui.Button(c, L("SFTP")).Clicked() {
			if d.sidePanel == sidePanelFiles {
				d.closeSidePanel()
			} else {
				d.sidePanel = sidePanelFiles
				d.resetFilePanelForHost(h.ID)
				if !d.tempTargetWaiting(h) && !d.filesLoaded {
					d.loadFiles(h.ID, d.filesDir)
				}
			}
		}
		if ui.Button(c, L("主机概况")).Clicked() {
			if d.sidePanel == sidePanelStats {
				d.closeSidePanel()
			} else {
				d.sidePanel = sidePanelStats
				d.loadHostStats(h, true)
			}
		}
		if ui.Button(c, L("关闭临时连接")).Clicked() {
			d.clearLocalTarget(ls)
		}
	})
}

func (d *desk) localStatusText() string {
	return localStatusTextFor(d.currentLocalSession())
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

func (d *desk) localStatusKey() string {
	return localStatusKeyFor(d.currentLocalSession())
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
