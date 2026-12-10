package ui

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

type stalledSSH struct {
	ln       net.Listener
	accepted chan struct{}
	release  chan struct{}
}

func newStalledSSH(t *testing.T) *stalledSSH {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &stalledSSH{ln: ln, accepted: make(chan struct{}, 4), release: make(chan struct{})}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			s.accepted <- struct{}{}
			go func() {
				<-s.release
				_ = conn.Close()
			}()
		}
	}()
	t.Cleanup(func() {
		close(s.release)
		_ = ln.Close()
	})
	return s
}

func (s *stalledSSH) port() int { return s.ln.Addr().(*net.TCPAddr).Port }

func (s *stalledSSH) waitAccepted(t *testing.T) {
	t.Helper()
	select {
	case <-s.accepted:
	case <-time.After(3 * time.Second):
		t.Fatal("connection was not accepted")
	}
}

func TestForceDisconnectDoesNotWaitForSlowHandshake(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	srv := newStalledSSH(t)
	h := saveHost(t, d.app, HostInput{Name: "stalled", Address: "127.0.0.1", Port: srv.port(), Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true})

	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = d.app.Hub.Connect(context.Background(), h.ID)
	}()
	srv.waitAccepted(t)

	start := time.Now()
	d.app.Hub.ForceDisconnect(h.ID)
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("force disconnect blocked for %s", elapsed)
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("in-flight connect did not stop after force disconnect")
	}
}

func TestClosingConnectingTabReturnsImmediately(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	srv := newStalledSSH(t)
	h := saveHost(t, d.app, HostInput{Name: "stalled-tab", Address: "127.0.0.1", Port: srv.port(), Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true})
	d.reloadHosts()
	d.openTerminal(h.ID)
	srv.waitAccepted(t)

	start := time.Now()
	d.closeTabsNow([]workTab{{ID: "host:" + h.ID, Kind: "host", HostID: h.ID, Title: h.Name}})
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("closing a connecting tab blocked for %s", elapsed)
	}
	if len(d.tabs) != 0 || d.screen != screenOverview || d.status[h.ID] != "" {
		t.Fatalf("tab did not close cleanly: tabs=%d screen=%s status=%q", len(d.tabs), d.screen, d.status[h.ID])
	}
}

func TestCtrlRReconnectsDisconnectedHost(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	srv := newStalledSSH(t)
	h := saveHost(t, d.app, HostInput{Name: "retry", Address: "127.0.0.1", Port: srv.port(), Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true})
	d.reloadHosts()
	d.openHost(h.ID)
	ts := d.termFor(h.ID)
	ts.err = "连接失败"
	d.status[h.ID] = "error"

	tt := ui.NewTester(d.rootView, 1200, 760)
	frameT(d, tt)
	before := ts.attempt.Load()
	tt.Key(ui.Cmd, ui.KeyR)
	frameT(d, tt)
	srv.waitAccepted(t)
	if ts.attempt.Load() <= before {
		t.Fatal("Ctrl+R did not start a new connection attempt")
	}
	if !ts.connecting.Load() || d.status[h.ID] != "connecting" {
		t.Fatalf("reconnect state: connecting=%v status=%q", ts.connecting.Load(), d.status[h.ID])
	}
	// Cleanup is handled by app.Close; calling forceDisconnectHost here races
	// the in-flight connection callback that this test intentionally leaves
	// unresolved.
}
