package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	toolSettings = "settings"
	toolFlow     = "flow"
	toolTask     = "task"
)

// toolWindow is one native window for a secondary working surface (settings,
// a flow package editor or a task editor). The terminal stays in the main
// window, so opening settings or editing a flow never replaces the active
// shell.
type toolWindow struct {
	Kind     string
	Win      *mygo.Window
	Ver      *ui.Signal[int]
	Closing  bool
	ThemeKey string
}

func (d *desk) useToolWindows() bool {
	return d != nil && d.win != nil && !d.win.IsDestroyed()
}

func (d *desk) ensureToolWindows() {
	if d.toolWindows == nil {
		d.toolWindows = map[string]*toolWindow{}
	}
}

func (d *desk) toolWindow(kind string) *toolWindow {
	if d.toolWindows == nil {
		return nil
	}
	return d.toolWindows[kind]
}

func toolWindowTitle(d *desk, kind string) string {
	switch kind {
	case toolSettings:
		return "Fletra " + L("设置")
	case toolFlow:
		if d != nil {
			if name := strings.TrimSpace(d.flowDraft.Name); name != "" {
				return "Fletra " + L("编排") + " - " + name
			}
		}
		return "Fletra " + L("新建编排包")
	case toolTask:
		if d != nil {
			if name := strings.TrimSpace(d.taskDraft.Name); name != "" {
				return "Fletra " + L("任务") + " - " + name
			}
		}
		return "Fletra " + L("新建任务")
	default:
		if isSFTPToolKind(kind) {
			hostID := sftpHostIDForKind(kind)
			if d != nil {
				if h, ok := d.host(hostID); ok && strings.TrimSpace(h.Address) != "" {
					return "Fletra SFTP - " + strings.TrimSpace(h.Address)
				}
			}
			return "Fletra SFTP"
		}
		return "Fletra"
	}
}

func toolWindowSize(kind string, cw, ch int) (int, int) {
	width, height := 1040, 760
	switch kind {
	case toolSettings:
		width, height = 1040, 760
	case toolFlow:
		width, height = 1120, 800
	case toolTask:
		width, height = 1120, 800
	default:
		if isSFTPToolKind(kind) {
			width, height = 980, 720
		}
	}
	if cw > 0 {
		if w := int(float32(cw) * 0.84); w < width {
			width = w
		}
	}
	if ch > 0 {
		if h := int(float32(ch) * 0.88); h < height {
			height = h
		}
	}
	if width < 760 {
		width = 760
	}
	if height < 520 {
		height = 520
	}
	return width, height
}

// showToolWindow raises an existing tool window or creates a new native one.
func (d *desk) showToolWindow(kind string) {
	if !d.useToolWindows() {
		return
	}
	d.ensureToolWindows()
	if tw := d.toolWindow(kind); tw != nil && tw.Win != nil && !tw.Win.IsDestroyed() {
		d.syncToolWindowTitle(kind)
		tw.Win.Show()
		tw.Win.Focus()
		d.bumpToolWindow(kind)
		return
	}
	width, height := toolWindowSize(kind, 0, 0)
	x, y := 0, 0
	if d.win != nil {
		cw, ch := d.win.Size()
		width, height = toolWindowSize(kind, cw, ch)
		if r := d.win.Bounds(); r.Width > 0 && r.Height > 0 {
			x = r.X + 48
			y = r.Y + 42
		}
	}
	if isSFTPToolKind(kind) {
		// Cascade per-host SFTP windows so two hosts do not open exactly on
		// top of each other; the title bar IP still tells them apart.
		open := 0
		for other, tw := range d.toolWindows {
			if isSFTPToolKind(other) && tw != nil && tw.Win != nil && !tw.Win.IsDestroyed() {
				open++
			}
		}
		x += 28 * (open % 6)
		y += 28 * (open % 6)
	}
	tw := &toolWindow{Kind: kind, Ver: ui.NewSignal(0), ThemeKey: ""}
	stateKey := "tool-" + strings.ReplaceAll(kind, ":", "-")
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     toolWindowTitle(d, kind),
		Width:     width,
		Height:    height,
		X:         x,
		Y:         y,
		MinWidth:  680,
		MinHeight: 460,
		StateKey:  stateKey,
		Content:   ui.View(func() { d.toolWindowView(kind) }),
	})
	tw.Win = win
	d.toolWindows[kind] = tw
	win.OnClosed(func() {
		if d.toolWindows[kind] == tw {
			delete(d.toolWindows, kind)
		}
		d.cancelOwnedDialogs(kind)
		wasClosing := tw.Closing
		tw.Win = nil
		tw.Closing = false
		// Title-bar close does not pass through the main input observer;
		// rebuild once so dock active states and pending dialogs catch up.
		// Programmatic closes already refresh their caller's view.
		if !wasClosing {
			d.update(func() {})
		}
	})
	win.Show()
	win.Focus()
}

func (d *desk) syncToolWindowTitle(kind string) {
	tw := d.toolWindow(kind)
	if tw == nil || tw.Win == nil || tw.Win.IsDestroyed() {
		return
	}
	title := toolWindowTitle(d, kind)
	if tw.Win != nil {
		tw.Win.SetTitle(title)
	}
}

func (d *desk) bumpToolWindow(kind string) {
	tw := d.toolWindow(kind)
	if tw == nil || tw.Win == nil || tw.Win.IsDestroyed() || tw.Ver == nil {
		return
	}
	win, ver := tw.Win, tw.Ver
	defer d.recoverCrash("window.tool.refresh")
	win.Update(func() {
		ver.Set(ver.Get() + 1)
	})
}

func (d *desk) closeToolWindows() {
	for kind, tw := range d.toolWindows {
		if tw == nil || tw.Win == nil || tw.Win.IsDestroyed() {
			delete(d.toolWindows, kind)
			continue
		}
		tw.Closing = true
		tw.Win.Close()
	}
}

func (d *desk) toolWindowOpen(kind string) bool {
	tw := d.toolWindow(kind)
	return tw != nil && tw.Win != nil && !tw.Win.IsDestroyed()
}

// cancelOwnedDialogs clears prompts and confirmations owned by a tool window
// that is closing, so a hidden dialog cannot stick around for a later reopen.
func (d *desk) cancelOwnedDialogs(kind string) {
	if kind == "" {
		return
	}
	if d.prompt.Open && d.prompt.Owner == kind {
		d.prompt.Open = false
		d.prompt.Owner = ""
		d.prompt.Action = nil
	}
	if d.confirm.Open && d.confirm.Owner == kind {
		d.confirm.Open = false
		d.confirm.Owner = ""
		d.confirm.Action = nil
		d.confirm.CheckboxFunc = nil
	}
}

// closeToolWindow closes one secondary window and forgets it at once, so the
// state map and title/open checks do not wait for the native close callback.
func (d *desk) closeToolWindow(kind string) {
	tw := d.toolWindow(kind)
	if tw == nil {
		return
	}
	delete(d.toolWindows, kind)
	d.cancelOwnedDialogs(kind)
	if tw.Win != nil && !tw.Win.IsDestroyed() {
		tw.Closing = true
		tw.Win.Close()
	}
	tw.Win = nil
	tw.Closing = false
}

// refreshSFTPToolWindows rebuilds open per-host SFTP windows after a listing
// or transfer queue changed without touching unrelated tool windows more than
// their own refresh already does.
func (d *desk) refreshSFTPToolWindows() {
	if d.shuttingDown.Load() {
		return
	}
	for kind := range d.toolWindows {
		if isSFTPToolKind(kind) {
			d.bumpToolWindow(kind)
		}
	}
}

func (d *desk) refreshToolWindows() bool {
	if d.shuttingDown.Load() {
		return false
	}
	refreshed := false
	for kind, tw := range d.toolWindows {
		if tw == nil || tw.Win == nil || tw.Win.IsDestroyed() {
			continue
		}
		d.syncToolWindowTitle(kind)
		d.bumpToolWindow(kind)
		refreshed = true
	}
	return refreshed
}

// toolWindowView is the root content of a secondary window. It mirrors the
// main window's input/rebuild loop at a smaller scale: pointer clicks and
// non-text keys ask for one rebuild, while typing stays with the focused
// field and is not interrupted.
func (d *desk) toolWindowView(kind string) {
	tw := d.toolWindow(kind)
	if tw == nil {
		return
	}
	applyModernTheme(d.settings.Theme, &tw.ThemeKey)
	d.installSftpSelectionWatches()
	d.syncToolWindowTitle(kind)
	d.toolWindowShortcuts(kind)

	root := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.Overflow(s.Clip))
	root.Children(func() {
		ui.Dynamic(func() {
			tw.Ver.Get()
			d.toolWindowBody(kind)
		})
	})
	root.ObserveInput(func(ev ui.InputEvent) {
		d.afterToolInput(kind, ev)
	})
}

func (d *desk) afterToolInput(kind string, ev ui.InputEvent) {
	if typingInput(ev) {
		if c := ui.Current(); c != nil && c.FocusTakesText() {
			return
		}
	}
	if isSFTPToolKind(kind) {
		if v := d.sftpViewIf(sftpHostIDForKind(kind)); v != nil {
			switch ev.Kind {
			case ui.InputPointerDown:
				if ev.Button == 0 {
					v.tableActivated = false
					v.pointerRegion = d.sftpTableDataHit(v, ev.X, ev.Y)
				}
				return
			case ui.InputPointerUp:
				if ev.Button == 0 && !ev.Canceled && v.pointerRegion != "" && !v.tableActivated {
					v.pointerRegion = ""
					return
				}
				v.pointerRegion = ""
			}
		}
	}
	switch ev.Kind {
	case ui.InputPointerDown:
		return
	case ui.InputPointerUp:
		if ev.Button == 1 && !ev.Canceled {
			return
		}
	case ui.InputKeyUp:
		return
	}
	schedule := func() { d.bumpToolWindow(kind) }
	if c := ui.Current(); c != nil {
		c.Post(func() {
			if d.shuttingDown.Load() {
				return
			}
			schedule()
		})
		return
	}
	schedule()
}

func (d *desk) toolWindowBody(kind string) {
	if d.shuttingDown.Load() {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.Shrink(1), s.Basis(0), s.Background(s.Palette.Background)).Children(func() {
		switch kind {
		case toolSettings:
			d.settingsView()
		case toolFlow:
			d.flowWindowHeader()
			d.flowView()
		case toolTask:
			d.taskWindowHeader()
			d.taskView()
		default:
			if isSFTPToolKind(kind) {
				d.sftpWindowContent(sftpHostIDForKind(kind))
			}
		}
	})
	if tw := d.toolWindow(kind); tw != nil {
		d.directDialogs = true
		d.dialogScope = kind
		d.toolWindowDialogs()
		d.dialogScope = ""
		d.directDialogs = false
	}
}

// toolWindowDialogs renders the modal forms directly in this window. The
// main window has its own persistent DialogBase host; a tool window has no
// parent host, so each form is declared by the window that opened it.
func (d *desk) toolWindowDialogs() {
	d.hostModalView()
	d.csvImportView()
	d.secretModalView()
	d.credentialModalView()
	d.commandsModalView()
	d.blockSecretPickerView()
	d.authModalView()
	d.hostKeyModalView()
	d.promptView()
	d.confirmView()
	d.pastePromptView()
}

func (d *desk) toolWindowShortcuts(kind string) {
	ui.Shortcut(ui.Cmd, ui.KeyS, func() {
		if isSFTPToolKind(kind) {
			return
		}
		switch kind {
		case toolSettings:
			d.saveSettings(false)
		case toolFlow:
			d.saveFlowDraft(false)
		case toolTask:
			if d.taskRunning {
				d.toastErr(L("任务正在运行，保存不会生效"))
				return
			}
			d.saveTaskDraft(false)
		}
		d.bumpToolWindow(kind)
	})
	if isSFTPToolKind(kind) {
		ui.Shortcut(ui.Cmd, ui.KeyR, func() {
			hostID := sftpHostIDForKind(kind)
			v := d.sftpViewIf(hostID)
			if v == nil {
				return
			}
			d.refreshFiles(hostID, v.filesDir)
			d.bumpToolWindow(kind)
		})
	}
}

func (d *desk) flowWindowHeader() {
	title := strings.TrimSpace(d.flowDraft.Name)
	if title == "" {
		title = L("新建编排包")
	}
	subtitle := fmt.Sprintf(L("%s 脚本 · %d 个输入文件 · 被 %d 个任务引用"),
		flowScriptLabel(d.flowDraft.ScriptType), len(d.flowDraft.InputFiles), len(d.flowTasks(d.flowDraft.ID)))
	ui.Row().Style(s.Padding(10, 18), s.Gap(10), s.Align(s.Center), s.Background(s.Palette.Background), s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(title).Style(s.FontSize(18), s.FontWeight(s.Bold), s.SingleLine(true))
			ui.Text(subtitle).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
		d.flowHeaderActions()
	})
}

func (d *desk) taskWindowHeader() {
	title := strings.TrimSpace(d.taskDraft.Name)
	if title == "" {
		title = L("新建任务")
	}
	flowName := L("未选择编排包")
	if f, ok := d.flowByID(d.taskDraft.FlowID); ok {
		flowName = f.Name
	}
	subtitle := fmt.Sprintf(L("%s · %d 台主机"), flowName, d.taskTargetCount(d.taskDraft))
	ui.Row().Style(s.Padding(10, 18), s.Gap(10), s.Align(s.Center), s.Background(s.Palette.Background), s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(title).Style(s.FontSize(18), s.FontWeight(s.Bold), s.SingleLine(true))
			ui.Text(subtitle).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
		d.taskHeaderActions()
	})
}
