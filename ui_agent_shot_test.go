package main

import (
	"encoding/json"
	"github.com/wuhen8/fletra/internal/agentproto"
	"testing"
	"time"
)

type agentShotWriter struct{}

func (agentShotWriter) Write([]byte) error    { return nil }
func (agentShotWriter) Resize(int, int) error { return nil }

func agentShotHost(t *testing.T, d *desk) (HostSummary, string) {
	t.Helper()
	id := "aabbcc112233"
	status := agentproto.AgentStatusPayload{
		ID: id, Ts: time.Now().Unix(), Uptime: 93600, CPUPercent: 18.4, MemPercent: 42.1,
		LocalIP: "10.0.0.42", PublicIPv4: "203.0.113.24", PublicIPv6: "2001:db8::24",
		OS: "linux 6.1", Arch: "amd64", CPUModel: "AMD Ryzen 7 5800X", CPUCores: 8, MemTotal: "16.0 GB",
		Pty: false, Version: "0.1.59",
	}
	raw, _ := json.Marshal(status)
	if err := d.app.agents.applyStatusFor(id, raw); err != nil {
		t.Fatal(err)
	}
	d.app.agents.mu.Lock()
	d.app.agents.state = "connected"
	d.app.agents.lastError = ""
	d.app.agents.mu.Unlock()
	d.reloadHosts()
	h, err := d.app.store.Host(agentproto.HostID(id))
	if err != nil {
		t.Fatal(err)
	}
	ts := d.termFor(h.ID)
	ts.shell = agentShotWriter{}
	ts.emu.WriteString("\x1b[38;5;114medge@agent-01\x1b[0m:\x1b[38;5;111m~\x1b[0m$ uname -a\r\n")
	ts.emu.WriteString("Linux edge-01 6.1.0-18-amd64 x86_64 GNU/Linux\r\n")
	ts.emu.WriteString("\x1b[38;5;114medge@agent-01\x1b[0m:\x1b[38;5;111m~\x1b[0m$ systemctl status nginx --no-pager\r\n")
	ts.emu.WriteString("\x1b[32m●\x1b[0m nginx.service - A high performance web server\r\n")
	ts.emu.WriteString("     Loaded: loaded (/lib/systemd/system/nginx.service)\r\n")
	ts.emu.WriteString("     Active: \x1b[32mactive (running)\x1b[0m since 2026-11-20 09:12 CST\r\n")
	ts.emu.WriteString("\x1b[38;5;114medge@agent-01\x1b[0m:\x1b[38;5;111m~\x1b[0m$ ")
	d.status[h.ID] = "connected"
	d.openHost(h.ID)
	summary, _ := d.host(h.ID)
	return summary, id
}

func TestUIAgentShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h, _ := agentShotHost(t, d)
	d.sidePanel = ""
	d.openHost(h.ID)
	writeShot(t, "/tmp/ui-agent.png", d.view, 1358, 900)
	writeShot(t, "/tmp/ui-agent-1200.png", d.view, 1200, 760)
	writeShot(t, "/tmp/ui-agent-900.png", d.view, 900, 760)
}

func TestUIAgentSettingsShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.settings.MQTTEnabled = true
	d.settings.MQTTBrokerURL = "ssl://mqtt.example.com:8883"
	d.settings.MQTTUsername = "fletra"
	d.settings.MQTTClientID = "fletra-bastion"
	if err := d.app.store.SetSettings(d.settings); err != nil {
		t.Fatal(err)
	}
	_, _ = agentShotHost(t, d)
	d.settingsTab = "agent"
	d.openSettings()
	d.mqttPassword = ""
	writeShot(t, "/tmp/ui-agent-settings.png", d.view, 1358, 1500)
}

func TestUIEnglishAgentShots(t *testing.T) {
	d := newEnglishShotDesk(t)
	defer d.app.Close()
	_, _ = agentShotHost(t, d)
	writeShot(t, "/tmp/ui-en-agent.png", d.view, 1358, 900)
	d.settings = d.app.store.Settings()
	d.settings.MQTTEnabled = true
	d.settings.MQTTBrokerURL = "ssl://mqtt.example.com:8883"
	d.settings.MQTTUsername = "fletra"
	d.settings.MQTTClientID = "fletra-bastion"
	if err := d.app.store.SetSettings(d.settings); err != nil {
		t.Fatal(err)
	}
	d.settingsTab = "agent"
	d.openSettings()
	writeShot(t, "/tmp/ui-en-agent-settings.png", d.view, 1358, 1500)
	d.closeTabsNow([]workTab{{ID: "settings", Kind: "settings", Title: L("设置")}})
}

func writeAgentCommandShot(t *testing.T, d *desk, fn string, w, h int) {
	t.Helper()
	hst, _ := agentShotHost(t, d)
	ts := d.termFor(hst.ID)
	ts.emu.WriteString("\x1b[2J\x1b[H")
	ts.emu.WriteString(agentCommandPrompt + "ls -la /tmp\r\n")
	ts.emu.WriteString("total 12\r\n")
	ts.emu.WriteString("drwxr-xr-x 2 root root 4096 Nov 23 08:31 release\r\n")
	ts.emu.WriteString("-rw-r--r-- 1 root root  287 Nov 23 09:02 host.key\r\n")
	ts.emu.WriteString(agentCommandPrompt + "cat /etc/hostname\r\n")
	ts.emu.WriteString("edge-01\r\n")
	ts.emu.WriteString(agentCommandPrompt + "df -h /\r\n")
	ts.emu.WriteString("Filesystem      Size  Used Avail Use% Mounted on\r\n")
	ts.emu.WriteString("/dev/sda2        78G   31G   44G  42% /\r\n")
	ts.emu.WriteString(agentCommandPrompt)
	d.sidePanel = ""
	writeShot(t, fn, d.view, w, h)
}

func TestUIAgentCommandShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	writeAgentCommandShot(t, d, "/tmp/ui-agent-command.png", 1358, 900)
	writeAgentCommandShot(t, d, "/tmp/ui-agent-command-900.png", 900, 760)
}

func TestUIEnglishAgentCommandShot(t *testing.T) {
	d := newEnglishShotDesk(t)
	defer d.app.Close()
	writeAgentCommandShot(t, d, "/tmp/ui-en-agent-command.png", 1358, 900)
}

func TestUIAgentModalShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	summary, _ := agentShotHost(t, d)
	d.editHost(summary)
	writeShot(t, "/tmp/ui-agent-modal.png", d.view, 1358, 900)
}
