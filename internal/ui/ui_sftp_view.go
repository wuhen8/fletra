package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostdisplay"
	"github.com/wuhen8/fletra/internal/hostproto"
)

const (
	sidePanelStats = "stats"
	screenSFTP     = "sftp"
	toolSFTPPrefix = "sftp:"
)

// sftpView is one host's SFTP window state. Each host keeps its own
// directory, listing, selection, path draft and in-flight request sequence,
// so two SFTP popups never overwrite each other's listing or navigation.
type sftpView struct {
	HostID string

	filesSession string
	filesKey     string
	filesDir     string
	filesPath    string
	filesHome    string
	filesParent  string
	files        []FileEntry
	filesErr     string
	filesLoading bool
	filesLoaded  bool
	filesSeq     int
	fileAt       int

	fileSel            *ui.Signal[string]
	fileTableEl        ui.Element
	tableActivated     bool
	pointerRegion      string
	selectionWatchDone bool
}

func sftpToolKind(hostID string) string {
	return toolSFTPPrefix + hostID
}

func isSFTPToolKind(kind string) bool {
	return strings.HasPrefix(kind, toolSFTPPrefix)
}

func sftpHostIDForKind(kind string) string {
	return strings.TrimPrefix(kind, toolSFTPPrefix)
}

func (d *desk) sftpViewIf(hostID string) *sftpView {
	if hostID == "" || d.sftpViews == nil {
		return nil
	}
	return d.sftpViews[hostID]
}

func (d *desk) sftpView(hostID string) *sftpView {
	if d.sftpViews == nil {
		d.sftpViews = map[string]*sftpView{}
	}
	if v := d.sftpViews[hostID]; v != nil {
		return v
	}
	v := &sftpView{HostID: hostID}
	d.sftpViews[hostID] = v
	return v
}

// prepareSFTPView returns the host's window state, binding it to the host's
// active terminal session once. Reopening the same host keeps the directory
// and scroll position; a closed terminal session rebinds it in
// sftpSessionClosed.
func (d *desk) prepareSFTPView(hostID string) *sftpView {
	v := d.sftpView(hostID)
	if v.filesSession == "" || v.filesKey == "" {
		session := d.sessionForHost(hostID)
		if session == "" {
			session = hostID
		}
		v.filesSession = session
		v.filesKey = d.fileConnKeyFor(session, hostID)
	}
	return v
}

// openSFTPWindow opens or raises the host's independent SFTP window. In a
// real window each host gets its own native tool window; the windowless
// screen fallback renders the same content inside the test window.
func (d *desk) openSFTPWindow(h HostSummary) {
	if h.ID == "" {
		return
	}
	if hostproto.IsAgent(h.Protocol) {
		d.toast(L("Agent 主机不支持 SFTP；请使用 SSH 主机。"))
		d.invalidate()
		return
	}
	if hostproto.IsFTP(h.Protocol) {
		d.toast(L("FTP 主机请直接使用文件管理页"))
		d.invalidate()
		return
	}
	v := d.prepareSFTPView(h.ID)
	d.bottomPanel = ""
	if d.useToolWindows() {
		if !d.tempTargetWaiting(h) && !v.filesLoaded && !v.filesLoading {
			d.loadFiles(h.ID, v.filesDir)
		}
		d.showToolWindow(sftpToolKind(h.ID))
		return
	}
	// Windowless fallback (tests and headless runs): remember the host's open
	// window without taking over the main terminal page.
	if d.sftpOpen == nil {
		d.sftpOpen = map[string]bool{}
	}
	d.sftpOpen[h.ID] = true
	d.sftpHost = h.ID
	if !d.tempTargetWaiting(h) && !v.filesLoaded && !v.filesLoading {
		d.loadFiles(h.ID, v.filesDir)
	}
	d.invalidate()
}

func (d *desk) sftpWindowOpen(hostID string) bool {
	if hostID == "" {
		return false
	}
	if d.useToolWindows() {
		return d.toolWindowOpen(sftpToolKind(hostID))
	}
	return d.sftpOpen[hostID]
}

// sftpWindowSubtitle is the compact protocol/busy line inside the SFTP window.
func (d *desk) sftpWindowSubtitle(h HostSummary, v *sftpView) string {
	line := hostdisplay.ProtocolLine(h)
	if d.isTempHost(h.ID) {
		line = L("临时 SSH") + " · " + line
	}
	if v != nil {
		if v.filesLoading {
			line += L(" · 读取中…")
		} else if busy := d.sftpBusyText(h.ID); busy != "" {
			line += " · " + busy
		} else if d.tempTargetWaiting(h) {
			line += L(" · 等待连接")
		}
	}
	return line
}

func (d *desk) sftpBusyText(hostID string) string {
	active := 0
	first := ""
	for _, t := range d.transfers {
		if t.HostID != hostID || !transferActiveStatus(t.Status) {
			continue
		}
		active++
		if first == "" {
			first = transferBusyText(t)
		}
	}
	if active == 0 {
		return ""
	}
	if active == 1 {
		return first
	}
	return fmt.Sprintf(L("%d 项传输中"), active)
}

// sftpWindowContent is the body of one host's SFTP window.
func (d *desk) sftpWindowContent(hostID string) {
	h, ok := d.host(hostID)
	if !ok {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text(L("主机已删除")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
		return
	}
	v := d.prepareSFTPView(hostID)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(10, 14, 14, 14), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Icon(iconTransfer).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
			ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
				ui.Text("SFTP").Style(s.FontSize(12), s.FontWeight(s.Bold), s.SingleLine(true))
				ui.Text(d.sftpWindowSubtitle(h, v)).Style(s.FontSize(9), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
			if v.filesLoading {
				ui.Spinner().Style(s.Width(13), s.Height(13)).Label(L("正在加载目录"))
			}
		})
		d.filesTabView(h, v)
	})
}

func (d *desk) sftpScreenView() {
	hostID := d.sftpHost
	if hostID == "" {
		return
	}
	d.sftpWindowContent(hostID)
}

// sftpDialogOwner scopes a file dialog to the SFTP window that opened it.
// The main window and other tool windows skip prompts owned by another scope.
func (d *desk) sftpDialogOwner(hostID string) string {
	if d.useToolWindows() && d.toolWindowOpen(sftpToolKind(hostID)) {
		return sftpToolKind(hostID)
	}
	return ""
}

// sftpParentWindow is the native parent for file pickers opened from a host's
// SFTP window, so the dialog appears over that window instead of the main one.
func (d *desk) sftpNativeParent(hostID string) *mygo.Window {
	if tw := d.toolWindow(sftpToolKind(hostID)); tw != nil && tw.Win != nil && !tw.Win.IsDestroyed() {
		return tw.Win
	}
	return d.win
}

// modalInScope limits owner-scoped dialogs to the window that opened them.
// Unscoped dialogs keep their existing behavior in every window.
func (d *desk) modalInScope(owner string) bool {
	return owner == "" || d.dialogScope == owner
}
