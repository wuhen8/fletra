package ui

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestTerminalConnectBumpsSessionSignal(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	srv := startTestSSH(t, "pw")
	h := saveHost(t, d.app, HostInput{Name: "signal-host", Address: "127.0.0.1", Port: srv.port(), Username: "deploy", AuthMode: AuthPassword, Password: "pw", PasswordChanged: true})
	d.reloadHosts()
	d.openHost(h.ID)

	session := d.sessionForHost(h.ID)
	ts := d.termForSession(session)
	d.openTerminal(h.ID)
	if !ts.connecting.Load() {
		t.Fatal("openTerminal did not enter the connecting state")
	}
	waitFor(t, func() bool {
		return ts.shellWriter() != nil && ts.attemptSettled.Load()
	})
	if ts.connecting.Load() {
		t.Fatal("terminal still connecting after shell became ready")
	}
	if d.status[h.ID] != "connected" {
		t.Fatalf("host status = %q, want connected", d.status[h.ID])
	}
}

func TestTerminalConnSignalRemakesOnlyTerminalSlot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := HostSummary{ID: "slot-host", Name: "slow-host", Protocol: ProtocolSSH}
	d.hosts = append(d.hosts, h)
	session := d.sessionForHost(h.ID)
	d.current = h.ID
	d.currentSession = session
	ts := d.termForSession(session)
	ts.connecting.Store(true)

	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			d.terminalConnDynamic(ts, func() {
				d.hostTerminalBody(h, ts)
			})
		})
	}, 800, 500)
	tt.Frame()
	if !tt.HasText("正在建立 SSH 终端…") {
		t.Fatal("connecting slot did not render its spinner text")
	}

	ts.connecting.Store(false)
	ts.emu.WriteString("ready$ ")
	ts.setShell(shotTermWriter{})
	ts.bumpConn()
	tt.Frame()
	if tt.HasText("正在建立 SSH 终端…") {
		t.Fatal("terminal slot stayed on the connecting text after connVer changed")
	}
	if _, ok := tt.Find("主机终端 slow-host"); !ok {
		t.Fatal("finished connect did not mount the terminal canvas")
	}

	ts.err = "unable to authenticate"
	ts.bumpConn()
	tt.Frame()
	if !tt.HasText("连接失败") {
		t.Fatal("failed connect did not switch the slot to the error state")
	}
}
