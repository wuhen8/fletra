package ui

import (
	"os/exec"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestHostStatsCommandParses(t *testing.T) {
	out, err := exec.Command("/bin/sh", "-c", hostStatsCommand).CombinedOutput()
	if err != nil {
		t.Fatalf("hostStatsCommand: %v\n%s", err, out)
	}
	st, err := parseHostStats(string(out))
	if err != nil {
		t.Fatal(err)
	}
	if st.Host == "" || st.Host == "—" || st.OS == "" || st.Kernel == "" {
		t.Fatalf("system fields: %+v", st)
	}
	if st.CPUCores <= 0 {
		t.Fatalf("cpu cores = %d", st.CPUCores)
	}
	if st.MemTotalKB == 0 || st.MemUsedKB > st.MemTotalKB {
		t.Fatalf("memory = %+v", st)
	}
	if st.UptimeSec == 0 {
		t.Fatalf("uptime = %d", st.UptimeSec)
	}
	if len(st.Disks) == 0 {
		t.Fatal("no disk mounts")
	}
	if st.CPUPct < 0 || st.CPUPct > 100 {
		t.Fatalf("cpu pct = %f", st.CPUPct)
	}
}

func TestHostSideRailPanels(t *testing.T) {
	d := newTestDesk(t)
	h, err := NewHosts(d.app).Save(HostInput{Name: "rail", Address: "127.0.0.1", Port: 22, Username: "root", AuthMode: AuthAuto})
	if err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	d.openHost(h.ID)
	v := d.prepareSFTPView(h.ID)
	v.filesLoaded = true
	v.filesDir = "/"
	now := time.Now()
	d.hostStats[h.ID] = &hostStatsState{FetchedAt: now, Data: hostStats{
		Host: "rail", OS: "Ubuntu 24.04", Kernel: "6.8", Arch: "x86_64", CPUModel: "Test CPU",
		CPUCores: 8, CPUPct: 37.2, Load1: .8, Load5: .5, Load15: .3,
		MemTotalKB: 8 << 20, MemUsedKB: 5 << 20, MemPct: 62.5,
		Disks:     []hostMount{{Mount: "/", TotalKB: 40 << 20, UsedKB: 24 << 20, UsedPct: 60}},
		NetIfaces: "eth0", NetRxRate: 2 << 20, NetTxRate: 300 << 10,
		NetRxTotal: 2 << 30, NetTxTotal: 1 << 30, UptimeSec: 3 * 86400,
		Processes: 123, Users: 2, TCPConns: 45,
	}}
	tt := ui.NewTester(d.rootView, 1200, 820)
	frameT(d, tt)
	if !tt.HasText("SFTP") || !tt.HasText("主机概况") {
		t.Fatalf("bottom dock host tools missing: %q", tt.Texts())
	}
	if err := clickT(d, tt, "SFTP"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if !d.sftpWindowOpen(h.ID) {
		t.Fatalf("SFTP window did not open for %s", h.ID)
	}
	// Render the SFTP window content explicitly; real builds show it in a
	// separate native window while the main page stays on the terminal.
	d.screen = screenSFTP
	d.sftpHost = h.ID
	frameT(d, tt)
	if !tt.HasText("远程目录") || !tt.HasText("SFTP") {
		t.Fatalf("SFTP window missing: texts=%q", tt.Texts())
	}
	d.screen = screenHost
	frameT(d, tt)
	if err := clickT(d, tt, "主机概况"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if d.sidePanel != sidePanelStats {
		t.Fatalf("stats panel missing: %q", d.sidePanel)
	}
	for _, want := range []string{"CPU", "内存", "磁盘", "网络", "37.2%"} {
		if !tt.HasText(want) {
			t.Fatalf("stats panel missing %q: %q", want, tt.Texts())
		}
	}
	if err := clickT(d, tt, "收起侧栏"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if d.sidePanel != "" {
		t.Fatalf("stats panel did not collapse: %q", d.sidePanel)
	}
}
