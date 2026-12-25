package ui

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
	"github.com/wuhen8/fletra/internal/localssh"
)

func (d *desk) localBoundHost(ls *localSession) (HostSummary, bool) {
	if ls == nil || ls.HostID == "" {
		return HostSummary{}, false
	}
	h, ok := d.host(ls.HostID)
	if !ok || !hostproto.IsSSH(h.Protocol) {
		return HostSummary{}, false
	}
	return h, true
}

func (d *desk) isTempHost(id string) bool {
	return d.app != nil && d.app.Store != nil && d.app.Store.IsTempHost(id)
}

func (d *desk) tempTargetWaiting(h HostSummary) bool {
	return d.isTempHost(h.ID) && d.app.Store.TempControl(h.ID) == ""
}

// hostStatus reports connection state for status dots. A temporary target's
// connection lives in the local terminal's ssh process, not the connection
// manager, so its presence is tracked by the control socket instead.
func (d *desk) hostStatus(id string) string {
	if d.isTempHost(id) {
		if d.app.Store.TempControl(id) == "" {
			return "connecting"
		}
		return "connected"
	}
	return d.status[id]
}

// tempStatusText labels temporary targets explicitly instead of showing the
// saved-host "disconnected" wording while their terminal is waiting or live.
func (d *desk) tempStatusText(id string) string {
	if d.app.Store.TempControl(id) == "" {
		return L("等待本地终端连接")
	}
	return L("已连接")
}

// applyLocalSSHCommand turns a typed ssh command into an in-memory target
// for this local terminal. The target never enters the saved host list and
// goes away with the session.
func (d *desk) applyLocalSSHCommand(ls *localSession, line string) {
	if ls == nil {
		return
	}
	if localssh.IsExitCommand(line) {
		d.clearLocalTarget(ls)
		d.invalidate()
		return
	}
	target, ok := localssh.ParseCommand(line)
	if !ok {
		return
	}
	h := d.buildTempHost(ls, target)
	id := h.ID
	if cur, ok := d.host(ls.HostID); ok && d.isTempHost(ls.HostID) && cur.Address == h.Address && cur.Port == h.Port && cur.Username == h.Username {
		d.watchLocalControl(ls, cur.ID)
		d.invalidate()
		return
	}
	d.clearLocalTarget(ls)
	d.app.Store.SetTempHost(h, "")
	ls.HostID = id
	ls.InputLine = ""
	ls.Title = L("本地 SSH") + " · " + target.Display()
	d.ensureLocalTab(ls.ID, ls.Title)
	d.watchLocalControl(ls, id)
	// Typing in the terminal does not rebuild the view, so refresh here to
	// show the temporary-SSH bar and the updated tab title immediately.
	d.invalidate()
}

// watchLocalControl waits for the ssh command to create its OpenSSH control
// socket, then loads SFTP through that already-authenticated connection.
func (d *desk) watchLocalControl(ls *localSession, hostID string) {
	if ls == nil || ls.Control == nil || hostID == "" {
		return
	}
	ctrl := ls.Control
	go func() {
		defer d.recoverBackground("ui_local_ssh")
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		socket, err := ctrl.WaitSocket(ctx)
		if err != nil || socket == "" {
			return
		}
		d.updateSidePanel(func() {
			if ls.HostID != hostID {
				return
			}
			d.app.Store.SetTempControl(hostID, socket)
			if v := d.sftpViewIf(hostID); v != nil {
				v.filesLoaded = false
				if d.sftpWindowOpen(hostID) {
					d.loadFiles(hostID, v.filesDir)
				}
			}
			if ls := d.currentLocalSession(); ls != nil && ls.HostID == hostID && d.sidePanel == sidePanelStats {
				if h, ok := d.host(hostID); ok {
					d.loadHostStats(h, true)
				}
			}
		})
	}()
}

func (d *desk) buildTempHost(ls *localSession, target localssh.Target) HostConfig {
	port := target.Port
	if !target.HasPort || port == 0 {
		port = 22
	}
	user := strings.TrimSpace(target.User)
	if user == "" {
		user = localSSHUser()
	}
	keyPath := strings.TrimSpace(target.KeyPath)
	if keyPath != "" {
		keyPath = expandHome(keyPath)
	}
	now := time.Now()
	return HostConfig{
		ID:        "local-temp:" + ls.ID,
		Name:      target.Display(),
		Protocol:  ProtocolSSH,
		Address:   target.Host,
		Port:      port,
		Username:  user,
		AuthMode:  AuthAuto,
		KeyPath:   keyPath,
		ProxyJump: target.ProxyJump,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// clearLocalTarget drops the one-off target of a local terminal, its side
// panel data and any SSH connection opened for SFTP or stats.
func (d *desk) clearLocalTarget(ls *localSession) {
	if ls == nil || ls.HostID == "" {
		return
	}
	id := ls.HostID
	ls.HostID = ""
	ls.InputLine = ""
	ls.Title = L("本地终端")
	for i := range d.tabs {
		if d.tabs[i].ID == ls.ID {
			d.tabs[i].Title = ls.Title
			break
		}
	}
	if !d.isTempHost(id) {
		return
	}
	if d.app != nil && d.app.Hub != nil {
		d.app.Hub.ForceDisconnect(id)
	}
	d.app.Store.RemoveTempHost(id)
	delete(d.hostStats, id)
	delete(d.status, id)
	delete(d.connInfo, id)
	d.dropSFTPView(id)
	if d.sidePanel == sidePanelStats {
		d.closeSidePanel()
	}
}

// trackLocalCommand keeps a small line buffer for detecting an ssh command.
// Shell line editing can desynchronize it; any cursor/history key clears the
// buffer so it will not bind to a stale or guessed command.
func trackLocalCommand(ls *localSession, ev ui.InputEvent) (string, bool) {
	switch ev.Kind {
	case ui.InputText:
		if ev.Mods&(ui.Ctrl|ui.Super) == 0 {
			ls.InputLine += ev.Text
		}
	case ui.InputKeyDown:
		if ev.Mods&ui.Ctrl != 0 {
			switch ev.Key {
			case ui.KeyC, ui.KeyD, ui.KeyU, ui.KeyW, ui.KeyL:
				ls.InputLine = ""
			}
			return "", false
		}
		switch ev.Key {
		case ui.KeyEnter:
			line := strings.TrimSpace(ls.InputLine)
			ls.InputLine = ""
			return line, true
		case ui.KeyBackspace:
			runes := []rune(ls.InputLine)
			if len(runes) > 0 {
				ls.InputLine = string(runes[:len(runes)-1])
			}
		case ui.KeyTab, ui.KeyUp, ui.KeyDown, ui.KeyLeft, ui.KeyRight,
			ui.KeyHome, ui.KeyEnd, ui.KeyDelete, ui.KeyEscape:
			ls.InputLine = ""
		}
	}
	return "", false
}

func (d *desk) localTerminalInput(ls *localSession, ts *termState, ev ui.InputEvent) {
	line, submitted := trackLocalCommand(ls, ev)
	d.terminalInput(ts, ev)
	if submitted && line != "" {
		d.applyLocalSSHCommand(ls, line)
	}
}
