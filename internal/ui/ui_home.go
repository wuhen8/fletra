package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
)

func (d *desk) openHost(id string) {
	d.invalidateTerminalFrames()
	defer d.trimTerminalFrameCaches()
	d.section = "hosts"
	// If this host's only terminal lives in a detached window, bring that
	// window forward rather than silently opening a second shell for the same
	// host in the main window.
	if d.firstHostTab(id) == nil && d.focusDetachedHost(id) {
		return
	}
	d.screen = screenHost
	d.termFocus = "host"
	d.current = id
	d.bottomPanel = ""
	d.ensureHostTab(id)
	if tab := d.hostTabForSession(d.currentSession); tab == nil || tab.HostID != id {
		if first := d.firstHostTab(id); first != nil {
			d.currentSession = tabSession(*first)
		}
	}
	if tab := d.currentHostTab(); tab != nil {
		d.switchSidePanelTo(tab.ID)
	} else {
		d.switchSidePanelTo("host:" + id)
	}
	if h, ok := d.host(id); ok {
		if hostproto.IsAgent(h.Protocol) || !hostproto.IsSSH(h.Protocol) {
			d.closeSidePanel()
		}
	}
	if h, ok := d.host(id); ok && hostproto.IsFTP(h.Protocol) {
		d.screen = screenHost
	}
	if tab := d.currentHostTab(); tab != nil {
		d.lastTermTab = tab.ID
	} else {
		d.lastTermTab = "host:" + id
	}
	d.resetFilePanelForHost(id)
	delete(d.connInfo, id)
	if ts := d.terms[d.currentSession]; ts != nil {
		ts.wantFocus = true
		if ts.connInfo.Ok {
			d.connInfo[id] = ts.connInfo
		}
	}
	if d.sidePanel == "files" && !d.filesLoaded {
		d.loadFiles(id, d.filesDir)
	}
}

func valueOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func statusText(st string) string {
	switch st {
	case "connected":
		return L("已连接")
	case "online":
		return L("在线")
	case "offline":
		return L("离线")
	case "waiting":
		return L("等待上报")
	case "connecting":
		return L("连接中")
	case "error":
		return L("失败")
	default:
		return L("未连接")
	}
}

func (d *desk) emptyHosts() {
	ui.Column().Style(s.Padding(28, 32), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Row().Style(s.Width(44), s.Height(44), s.Radius(22), s.Background(s.Palette.Accent.Alpha(0.1)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(iconServer).Style(s.Width(22), s.Height(22), s.TextColor(s.Palette.Accent))
		})
		ui.Text(L("还没有主机")).Style(s.FontSize(15), s.FontWeight(s.Bold))
		ui.Text(L("先添加一台服务器，再选择凭据或填写密码/私钥，即可自动登录。")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Gap(8)).Children(func() {
			primaryIconButton(iconPlus, L("添加第一台主机")).OnClick(func() {
				d.openNewHost()
			})
			labeledIconButton(iconSettings, L("设置同步")).OnClick(func() {
				d.openSettings()
			})
		})
	})
}

// auxView ties an auxiliary native window to its own version signal. MyGo 1.0
// runs a view once, so a window that built its content without reading a
// signal would keep the state it opened with (for example, the editor's
// loading placeholder). Each window has its own signal: a signal belongs to
// the window that reads it, and rebuilding one window must not re-enter
// another window's engine.
func auxView(ver *ui.Signal[int], build func()) {
	ui.Dynamic(func() {
		ver.Get()
		build()
	})
}
