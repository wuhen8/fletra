package main

import (
	"testing"
	"time"
)

func TestUIStatsShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	d.openHost(h.ID)
	d.sidePanel = sidePanelStats
	d.status[h.ID] = "connected"
	d.connInfo[h.ID] = ConnectResult{Ok: true, ServerVersion: "OpenSSH_9.6p1 Ubuntu-3ubuntu13", LatencyMs: 18}
	d.hostStats[h.ID] = &hostStatsState{FetchedAt: time.Now(), Data: hostStats{
		Host: "prod-web-1", OS: "Ubuntu 24.04.1 LTS", Kernel: "6.8.0-45-generic", Arch: "x86_64", CPUModel: "Intel Xeon E5-2680 v4", CPUCores: 8, CPUPct: 34.5, Load1: 0.82, Load5: 0.65, Load15: 0.58,
		MemTotalKB: 16 * 1024 * 1024, MemUsedKB: 9_400_000, MemPct: 58, SwapTotal: 2 * 1024 * 1024, SwapUsed: 380 * 1024,
		Disks:    []hostMount{{Mount: "/", TotalKB: 80 * 1024 * 1024, UsedKB: 46 * 1024 * 1024, UsedPct: 57}, {Mount: "/data", TotalKB: 200 * 1024 * 1024, UsedKB: 120 * 1024 * 1024, UsedPct: 60}, {Mount: "/boot", TotalKB: 1 * 1024 * 1024, UsedKB: 180 * 1024, UsedPct: 18}},
		DiskRead: 18 * 1024 * 1024, DiskWrite: 4 * 1024 * 1024, NetRxRate: 2.4 * 1024 * 1024, NetTxRate: 0.8 * 1024 * 1024, NetRxTotal: 38 * 1024 * 1024 * 1024, NetTxTotal: 9 * 1024 * 1024 * 1024, NetIfaces: "eth0 eth1", UptimeSec: 38 * 24 * 3600, Processes: 203, Users: 3, TCPConns: 48, TempC: 42.5, HasTemp: true,
	}}
	writeShot(t, "/tmp/ui-stats-new.png", d.view, 1358, 855)
}
