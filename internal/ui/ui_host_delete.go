package ui

import (
	"fmt"
	"strings"

	"github.com/wuhen8/fletra/internal/hostdisplay"

	"github.com/wuhen8/fletra/internal/hostproto"
)

func (d *desk) confirmDeleteHosts(ids []string) {
	ids = uniqueNonEmptyIDs(ids)
	if len(ids) == 0 {
		return
	}
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		if h, ok := d.host(id); ok {
			names = append(names, h.Name)
		} else {
			names = append(names, id)
		}
	}
	if len(ids) == 1 {
		if h, ok := d.host(ids[0]); ok && hostproto.IsAgent(h.Protocol) {
			d.confirm = confirmState{
				Open:         true,
				Title:        L("隐藏 “") + h.Name + "”？",
				Message:      L("这台 Agent 会从主机列表隐藏并加入忽略列表，不再自动出现；可在 MQTT 设置中恢复。"),
				ConfirmLabel: L("隐藏"),
				Action: func() {
					go func() {
						defer d.recoverBackground("ui_host")
						d.update(func() {
							if err := d.deleteHostsNow(ids); err != nil {
								d.toastErr(err.Error())
								return
							}
							d.toast(L("Agent 已隐藏"))
						})
					}()
				},
			}
			d.invalidateModals()

			return
		}
	}
	agentCount := 0
	for _, id := range ids {
		if h, ok := d.host(id); ok && hostproto.IsAgent(h.Protocol) {
			agentCount++
		}
	}
	if len(ids) > 1 && agentCount == len(ids) {
		d.confirm = confirmState{
			Open:         true,
			Title:        fmt.Sprintf(L("隐藏选中的 %d 台 Agent？"), len(ids)),
			Message:      L("这些 Agent 会从主机列表隐藏并加入忽略列表，不再自动出现；可在 MQTT 设置中恢复。"),
			ConfirmLabel: L("隐藏"),
			Action: func() {
				go func() {
					defer d.recoverBackground("ui_host")
					d.update(func() {
						if err := d.deleteHostsNow(ids); err != nil {
							d.toastErr(err.Error())
							return
						}
						d.toast(fmt.Sprintf(L("已隐藏 %d 台 Agent"), len(ids)))
					})
				}()
			},
		}
		d.invalidateModals()

		return
	}
	title := L("删除 “") + names[0] + "”？"
	message := L("这台主机单独保存的密码与口令会一并删除，凭据库中的凭据不受影响。此操作无法撤销。")
	if len(ids) > 1 {
		preview := strings.Join(names, "、")
		if len([]rune(preview)) > 40 {
			preview = string([]rune(preview)[:40]) + "…"
		}
		title = fmt.Sprintf(L("删除选中的 %d 台主机？"), len(ids))
		message = fmt.Sprintf(L("将删除 %s。它们单独保存的密码与口令会一并删除，凭据库中的凭据不受影响。此操作无法撤销。"), preview)
	}
	d.confirm = confirmState{
		Open:    true,
		Danger:  true,
		Title:   title,
		Message: message,
		Action: func() {
			go func() {
				defer d.recoverBackground("ui_host")
				d.update(func() {
					err := d.deleteHostsNow(ids)
					if err != nil {
						d.toastErr(err.Error())
						return
					}
					if len(ids) == 1 {
						d.toast(L("主机已删除"))
					} else {
						d.toast(fmt.Sprintf(L("已删除 %d 台主机"), len(ids)))
					}
				})
			}()
		},
	}
	d.invalidateModals()

}

// deleteHostsNow removes hosts and all UI state that points at them. The
// caller is responsible for wrapping it in d.update.
func (d *desk) deleteHostsNow(ids []string) error {
	ids = uniqueNonEmptyIDs(ids)
	if len(ids) == 0 {
		return nil
	}
	doomed := make(map[string]bool, len(ids))
	removed := 0
	errs := make([]string, 0, len(ids))
	for _, id := range ids {
		if err := NewHosts(d.app).Remove(id); err != nil {
			errs = append(errs, err.Error())
			continue
		}
		doomed[id] = true
		removed++
	}
	if removed == 0 {
		return fmt.Errorf("%s", strings.Join(errs, "；"))
	}
	activeDeleted := false
	active := d.activeTabID()
	for _, t := range append([]workTab(nil), d.tabs...) {
		if t.Kind != "host" || !doomed[t.HostID] {
			continue
		}
		if t.ID == active {
			activeDeleted = true
		}
		d.cleanupTab(t)
		d.removeTab(t.ID)
	}
	for id := range doomed {
		d.forceDisconnectHostFully(id)
		d.dropFilePanelsForHost(id)
		d.dropTermState(id)
		delete(d.status, id)
		delete(d.batch, id)
		d.hostSelection().Delete(id)
	}
	if d.current != "" && doomed[d.current] {
		d.current = ""
		d.currentSession = ""
	}
	if activeDeleted || d.screen == screenHost && d.current == "" {
		d.goOverview()
	}
	d.reloadHosts()
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "；"))
	}
	return nil
}

func uniqueNonEmptyIDs(ids []string) []string {
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// hostTileDetail is the secondary host-list line for protocol tiles.
func hostTileDetail(h HostSummary) string {
	switch hostproto.ProtocolOf(h) {
	case ProtocolSerial:
		device := hostproto.SerialDeviceName(h.SerialPort)
		if device == "" {
			device = hostdisplay.Addr(h)
		}
		return device + " · " + hostproto.SerialFrameLine(h)
	case ProtocolAgent:
		return "MQTT · " + hostdisplay.Addr(h)
	default:
		return hostdisplay.Login(h)
	}
}

// sshOnlyIDs drops Telnet/serial hosts from actions that require SSH.
func (d *desk) sshOnlyIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if h, ok := d.host(id); ok && hostproto.IsSSH(h.Protocol) {
			out = append(out, id)
		}
	}
	return out
}
