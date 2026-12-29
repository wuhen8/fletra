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
	// WaitLayout defers launching the PTY until the terminal canvas has been
	// laid out once, so the shell starts with the real window grid. Starting a
	// shell at the fixed fallback size and resizing it afterwards made zsh's
	// PROMPT_SP end-of-line marker wrap and leave a stray "%" line on startup
	// when the restored window was narrower than the fallback grid.
	WaitLayout bool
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
	if ls == nil {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(28), s.Gap(10), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Row().Style(s.Width(48), s.Height(48), s.Radius(24), s.Background(s.Palette.Accent.Alpha(0.1)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(iconTerminal).Style(s.Width(24), s.Height(24), s.TextColor(s.Palette.Accent))
			})
			ui.Text(L("打开本地终端")).Style(s.FontSize(15), s.FontWeight(s.Bold))
			ui.Text(L("在当前电脑启动交互式 Shell；输入 ssh 后可通过底栏手动打开 SFTP 和主机概况。")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			primaryIconButton(iconPlay, L("新建本地终端")).OnClick(func() {
				d.openLocalTerminal()
			})
		})
		return
	}

	ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		if h, ok := d.localBoundHost(ls); ok && d.sidePanel != "" {
			d.dockedTerminalWorkspace(h, func() {
				ui.Column().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
					d.localTerminalPane(ls)
				})
			})
		} else {
			ui.Column().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
				d.localTerminalPane(ls)
			})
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

	d.termSearchBar(ts)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(terminalSurface), s.Overflow(s.Clip)).Label(L("终端区域")).Children(func() {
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
						ui.Button(L("查看终端设置")).OnClick(func() {
							d.openSettings()
							d.setSettingsTab("terminal")
						})
					})
				})
			case ls.Starting && ls.WaitLayout:
				// Mount the terminal canvas while the shell waits for its first
				// layout so the paint callback can measure the real grid and
				// start the PTY at that exact size.
				d.localTerminalCanvas(ls, ts, false)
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
				if running && !ts.search.active && ts.wantFocus {
					// Focus once, on request. AutoFocus here used to run on
					// every rebuild and pulled the focus back from the sidebar
					// search and other fields while the terminal stayed open.
					ts.wantFocus = false
					ts.handle.Focus()
					canvas.AutoFocus()
				}
			}
		})
	})
}

// drawLocalTerminalCanvas paints a local terminal and starts a pending shell
// once the canvas has measured the real grid.
func (d *desk) drawLocalTerminalCanvas(canvas ui.Element, ls *localSession, ts *termState) {
	canvas.Draw(func(p *ui.Painter, r ui.Rect) {
		d.drawTerminalLocked(p, r, ts, ts.handle.Focused())
		d.launchLocalSessionAfterLayout(ls)
	})
}

func (d *desk) localTerminalCanvas(ls *localSession, ts *termState, focused bool) ui.Element {
	_ = d.localSessionRunning(ls)
	canvas := d.terminalCanvasBox(L("本地终端 ")+filepathBase(ls.ShellPath), ts, func(ev ui.InputEvent) { d.localTerminalInput(ls, ts, ev) })
	d.drawLocalTerminalCanvas(canvas, ls, ts)
	canvas.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind != ui.PointerPress || ev.Button != 0 || ls == nil {
			return
		}
		// Clicking inside a terminal in the tiled view makes that local
		// session the active one, so the bottom SFTP/overview buttons target
		// its temporary SSH connection.
		d.termFocus = "local"
		d.currentLocal = ls.ID
	})
	return d.withTerminalMenu(canvas, ts, func(m *ui.Menu) { d.localTerminalMenuFor(m, ls) })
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

// syncLocalSidePanel keeps the tab-bound host overview drawer consistent
// when local tabs switch temporary targets. SFTP windows are independent and
// stay with their own temporary host.
func (d *desk) syncLocalSidePanel(ls *localSession) {
	h, ok := d.localBoundHost(ls)
	if !ok {
		d.closeSidePanel()
		return
	}
	if d.sidePanel == sidePanelStats {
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
	// Wait until the terminal canvas has been laid out once before spawning
	// the PTY. Starting at the fixed fallback 100x32 grid and sending
	// SIGWINCH after zsh already printed its first prompt made zsh's PROMPT_SP
	// end-of-line marker wrap and leave a stray "%" line when the real window
	// was narrower than the fallback grid.
	ls.WaitLayout = true
	ls.startSettled.Store(true)
	if d.win != nil && d.ver != nil {
		d.bumpView()
	}
}

// launchLocalSession spawns the PTY at the given grid size. It is called only
// after the terminal canvas has been laid out (or from a windowless test).
func (d *desk) launchLocalSession(ls *localSession, epoch uint64, control *localssh.Control, cols, rows int) {
	if ls == nil || ls.Term == nil {
		return
	}
	if cols < 2 {
		cols = termCols
	}
	if rows < 2 {
		rows = termRows
	}
	ls.WaitLayout = false
	ls.startSettled.Store(false)
	ts := ls.Term
	go func() {
		defer d.recoverBackground("ui_local")
		defer ls.startSettled.Store(true)
		var extra []string
		if control != nil {
			extra = control.Env()
		}
		sh, err := localshell.StartLocalShellSpec(ls.ShellSpec, cols, rows, extra...)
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
			d.updateOutput(func() {
				if epoch != ls.Epoch.Load() {
					return
				}
				if ts.emu != nil {
					title, cwd, notice := ts.title, ts.cwd, d.notice
					ts.feed(dataCopy)
					if d.win != nil && ts.handle.Valid() {
						// A visible canvas redraws itself; a hidden tab keeps
						// its emulator state and paints when it is shown.
						ts.handle.Repaint()
					}
					if d.win != nil && (ts.title != title || ts.cwd != cwd || d.notice != notice) {
						d.bumpView()
					}
					if d.win != nil && ts.title != title {
						d.syncDetachedTitles()
					}
					if d.win != nil && d.notice != notice {
						d.refreshDetachedWindows()
					}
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

// launchLocalSessionAfterLayout starts a pending local shell once the terminal
// canvas has measured its grid. drawTerminal has already resized the emulator
// to that grid, so the PTY, the emulator and zsh agree on the column count
// from the very first byte.
func (d *desk) launchLocalSessionAfterLayout(ls *localSession) {
	if ls == nil || !ls.WaitLayout || ls.Term == nil {
		return
	}
	cols, rows := ls.Term.geom.cols, ls.Term.geom.rows
	if cols < 2 || rows < 2 {
		return
	}
	d.launchLocalSession(ls, ls.Epoch.Load(), ls.Control, cols, rows)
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
	ls.WaitLayout = false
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
