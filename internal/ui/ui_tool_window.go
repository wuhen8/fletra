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
	tw := &toolWindow{Kind: kind, Ver: ui.NewSignal(0), ThemeKey: ""}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     toolWindowTitle(d, kind),
		Width:     width,
		Height:    height,
		X:         x,
		Y:         y,
		MinWidth:  680,
		MinHeight: 460,
		StateKey:  "tool-" + kind,
		Content:   ui.View(func() { d.toolWindowView(kind) }),
	})
	tw.Win = win
	d.toolWindows[kind] = tw
	win.OnClosed(func() {
		if d.toolWindows[kind] == tw {
			delete(d.toolWindows, kind)
		}
		tw.Win = nil
		tw.Closing = false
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
		}
	})
	if tw := d.toolWindow(kind); tw != nil {
		d.directDialogs = true
		d.toolWindowDialogs()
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
