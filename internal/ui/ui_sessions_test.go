package ui

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

type sessionTestShell struct {
	closed bool
}

func (s *sessionTestShell) Write([]byte) error    { return nil }
func (s *sessionTestShell) Resize(int, int) error { return nil }
func (s *sessionTestShell) Close() {
	s.closed = true
}

func TestHostSecondSessionOpensIndependentTab(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "session-host", Address: "10.0.0.40", Port: 22, AuthMode: AuthAuto})
	d.reloadHosts()
	d.ensureHostTab(h.ID)

	primaryShell := &sessionTestShell{}
	extraID := "host:" + h.ID + "#2"
	extraShell := &sessionTestShell{}
	d.terms[h.ID] = newTermState()
	d.terms[h.ID].shell = primaryShell
	d.terms[extraID] = newTermState()
	d.terms[extraID].shell = extraShell
	d.status[h.ID] = "connected"
	d.current = h.ID
	d.currentSession = h.ID

	d.openHostDoubleClick(h)

	if len(d.tabs) != 2 {
		t.Fatalf("tabs after second open = %+v", d.tabs)
	}
	if d.tabs[0].Session != h.ID || d.tabs[1].Session != extraID {
		t.Fatalf("sessions = %q / %q, want %q / %q", d.tabs[0].Session, d.tabs[1].Session, h.ID, extraID)
	}
	if d.tabs[1].Title != "session-host · 2" {
		t.Fatalf("second tab title = %q", d.tabs[1].Title)
	}
	if d.current != h.ID || d.currentSession != extraID || d.screen != screenHost {
		t.Fatalf("current = %s session=%s screen=%s", d.current, d.currentSession, d.screen)
	}
	if got := d.activeTerminalID(); got != extraID {
		t.Fatalf("active terminal = %q, want session %q", got, extraID)
	}
	if got := d.openTerminalIDs(); len(got) != 2 || got[0] != h.ID || got[1] != extraID {
		t.Fatalf("open terminal ids = %v", got)
	}
	if got := d.terminalState(extraID); got == nil || got.shell != extraShell {
		t.Fatalf("extra terminal state = %+v", got)
	}
	if got := d.terminalState(h.ID); got == nil || got.shell != primaryShell {
		t.Fatalf("primary terminal state = %+v", got)
	}
	if d.status[h.ID] != "connected" {
		t.Fatalf("status after opening second session = %q", d.status[h.ID])
	}
}

func TestHostSidebarDoubleClickAddsSession(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "sidebar-multi", Address: "10.0.0.42", Port: 22, AuthMode: AuthAuto})
	d.reloadHosts()
	d.ensureHostTab(h.ID)
	d.terms[h.ID] = newTermState()
	d.terms[h.ID].shell = &sessionTestShell{}
	extraID := "host:" + h.ID + "#2"
	d.terms[extraID] = newTermState()
	d.terms[extraID].shell = &sessionTestShell{}
	d.status[h.ID] = "connected"
	d.current = h.ID
	d.currentSession = h.ID

	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	doubleClickLabel(t, tt, "sidebar-multi")
	if len(d.tabs) != 2 {
		t.Fatalf("double click did not add a session: %+v", d.tabs)
	}
	if d.currentSession != extraID || d.activeTerminalID() != extraID {
		t.Fatalf("active session = %q id=%q, want %q", d.currentSession, d.activeTerminalID(), extraID)
	}
}

func TestConnectActionAlsoOpensNewSession(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "connect-multi", Address: "10.0.0.43", Port: 22, AuthMode: AuthAuto})
	d.reloadHosts()
	d.ensureHostTab(h.ID)
	d.terms[h.ID] = newTermState()
	d.terms[h.ID].shell = &sessionTestShell{}
	extraID := "host:" + h.ID + "#2"
	d.terms[extraID] = newTermState()
	d.terms[extraID].shell = &sessionTestShell{}
	d.status[h.ID] = "connected"
	d.current = h.ID
	d.currentSession = h.ID

	d.connectHosts([]string{h.ID})
	if len(d.tabs) != 2 || d.tabs[1].Session != extraID {
		t.Fatalf("batch connect did not open a new session: %+v", d.tabs)
	}
	if d.currentSession != extraID {
		t.Fatalf("active session = %q, want %q", d.currentSession, extraID)
	}
}

func TestSessionStatusDoesNotBleedAcrossTabs(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "status-isolated", Address: "10.0.0.44", Port: 22, AuthMode: AuthAuto})
	d.reloadHosts()
	d.ensureHostTab(h.ID)
	d.terms[h.ID] = newTermState()
	d.terms[h.ID].shell = &sessionTestShell{}
	d.status[h.ID] = "connected"
	d.current = h.ID
	d.currentSession = h.ID

	extraID := "host:" + h.ID + "#2"
	d.ensureTab(workTab{ID: extraID, Kind: "host", HostID: h.ID, Title: h.Name + " · 2", Session: extraID})
	d.currentSession = extraID
	d.terms[extraID] = newTermState()
	d.terms[extraID].err = "认证失败"
	if live := d.tabHasLiveTerminal(d.tabs[1]); live {
		t.Fatal("dead extra session borrowed the primary's live state")
	}
	if dot, _ := d.sessionDotStatus(d.tabs[1]); dot != "error" {
		t.Fatalf("extra session dot = %q, want error", dot)
	}
	if live := d.tabHasLiveTerminal(d.tabs[0]); !live {
		t.Fatal("primary session was marked dead by the extra session")
	}
}

func TestSSHHostDoubleClickOpensSecondShell(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	srv := startTestSSH(t, "pw")
	h := saveHost(t, d.app, HostInput{Name: "multi-shell", Address: "127.0.0.1", Port: srv.port(), Username: "deploy", AuthMode: AuthPassword, Password: "pw", PasswordChanged: true})
	d.reloadHosts()

	d.openTerminal(h.ID)
	waitFor(t, func() bool {
		return d.terms[h.ID] != nil && d.terms[h.ID].shellWriter() != nil && d.terms[h.ID].attemptSettled.Load()
	})
	primary := d.terms[h.ID].shell
	primaryKey := d.terms[h.ID].connKey
	before := d.app.Hub.StatusKey(h.ID, primaryKey)

	d.openHostDoubleClick(h)
	extraID := "host:" + h.ID + "#2"
	waitFor(t, func() bool {
		return d.terms[extraID] != nil && d.terms[extraID].shellWriter() != nil && d.terms[extraID].attemptSettled.Load()
	})
	if len(d.tabs) != 2 || d.tabs[1].Session != extraID {
		t.Fatalf("tabs = %+v", d.tabs)
	}
	if d.terms[extraID].shell == primary {
		t.Fatal("second session reused the first shell")
	}
	extraKey := d.terms[extraID].connKey
	if extraKey == primaryKey {
		t.Fatal("second session reused the first SSH connection key")
	}
	if st := d.app.Hub.StatusKey(h.ID, extraKey); !st.Connected {
		t.Fatal("second session did not establish its own SSH connection")
	}

	d.closeTabsNow([]workTab{d.tabs[1]})
	waitFor(t, func() bool { return d.terms[extraID] == nil })
	if d.terms[h.ID] == nil || d.terms[h.ID].shell == nil {
		t.Fatal("primary shell died with the extra tab")
	}
	if d.status[h.ID] != "connected" {
		t.Fatalf("status after closing extra = %q", d.status[h.ID])
	}
	if st := d.app.Hub.StatusKey(h.ID, primaryKey); !st.Connected || !st.Since.Equal(before.Since) {
		t.Fatalf("closing extra changed the primary connection: before=%v after=%v", before, st)
	}
	if st := d.app.Hub.StatusKey(h.ID, extraKey); st.Connected {
		t.Fatal("closing extra left its own SSH connection open")
	}

	d.closeTabsNow([]workTab{d.tabs[0]})
	waitFor(t, func() bool { return d.status[h.ID] == "" })
	if len(d.tabs) != 0 {
		t.Fatalf("tabs after closing all sessions = %+v", d.tabs)
	}
}

func TestClosingOneHostSessionKeepsTheOtherAlive(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "close-session", Address: "10.0.0.41", Port: 22, AuthMode: AuthAuto})
	d.reloadHosts()
	d.ensureHostTab(h.ID)

	primaryShell := &sessionTestShell{}
	extraID := "host:" + h.ID + "#2"
	extraShell := &sessionTestShell{}
	d.terms[h.ID] = newTermState()
	d.terms[h.ID].shell = primaryShell
	d.terms[extraID] = newTermState()
	d.terms[extraID].shell = extraShell
	d.status[h.ID] = "connected"
	d.current = h.ID
	d.currentSession = h.ID
	if d.filePanels == nil {
		d.filePanels = map[string]filePanelState{}
	}
	d.filePanels[h.ID] = filePanelState{}
	d.openHostDoubleClick(h)

	// Closing the active extra tab must close only that shell.
	// Closing the active extra tab must close only that shell.
	d.closeTabsNow([]workTab{d.tabs[1]})
	if !extraShell.closed {
		t.Fatal("extra shell was not closed")
	}
	if primaryShell.closed {
		t.Fatal("primary shell was closed with the extra tab")
	}
	if len(d.tabs) != 1 || d.tabs[0].Session != h.ID {
		t.Fatalf("remaining tabs = %+v", d.tabs)
	}
	// currentSession must fall back to the surviving primary tab.
	if d.currentSession != h.ID {
		t.Fatalf("current session = %q, want %q", d.currentSession, h.ID)
	}
	if d.status[h.ID] != "connected" {
		t.Fatalf("host status after one tab closed = %q", d.status[h.ID])
	}
	if d.terms[extraID] != nil {
		t.Fatal("closed session state was not removed")
	}
	if _, ok := d.filePanels[h.ID]; !ok {
		t.Fatal("closing one session dropped the shared SFTP panel")
	}

	// Closing the primary while the extra remains must not mark the host
	// disconnected, and host-level term resolution must follow the survivor.
	d.ensureHostTab(h.ID)
	extraShell = &sessionTestShell{}
	d.terms[extraID] = newTermState()
	d.terms[extraID].shell = extraShell
	d.status[h.ID] = "connected"
	d.openHostDoubleClick(h)
	// Use the second extra tab (the one just added) and close the primary
	// first, which leaves the extra tab active.
	primary := d.tabs[0]
	d.closeTabsNow([]workTab{primary})
	if !primaryShell.closed {
		t.Fatal("primary shell was not closed")
	}
	if extraShell.closed {
		t.Fatal("extra shell was closed with the primary")
	}
	if len(d.tabs) != 1 || tabSession(d.tabs[0]) != extraID {
		t.Fatalf("surviving tabs = %+v", d.tabs)
	}
	if d.status[h.ID] != "connected" {
		t.Fatalf("status after primary close = %q", d.status[h.ID])
	}
	if got := d.termFor(h.ID); got == nil || got.shell != extraShell {
		t.Fatalf("host term resolution = %+v, want surviving extra", got)
	}
	// The surviving tab owns the active terminal; closing it now ends the
	// host connection and clears the status.
	d.closeTabsNow([]workTab{d.tabs[0]})
	if !extraShell.closed {
		t.Fatal("last extra shell was not closed")
	}
	if d.status[h.ID] != "" {
		t.Fatalf("status after last session closed = %q", d.status[h.ID])
	}
	if len(d.tabs) != 0 {
		t.Fatalf("tabs after last close = %+v", d.tabs)
	}
	if _, ok := d.filePanels[h.ID]; ok {
		t.Fatal("last session close kept the SFTP panel snapshot")
	}
}

func TestHostSessionsUseIndependentSFTPConnections(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	srv := startTestSSH(t, "pw")
	h := saveHost(t, d.app, HostInput{Name: "multi-sftp", Address: "127.0.0.1", Port: srv.port(), Username: "deploy", AuthMode: AuthPassword, Password: "pw", PasswordChanged: true})
	d.reloadHosts()

	d.openTerminal(h.ID)
	waitFor(t, func() bool {
		return d.terms[h.ID] != nil && d.terms[h.ID].shellWriter() != nil && d.terms[h.ID].attemptSettled.Load()
	})
	d.openNewHostSession(h.ID)
	extraID := "host:" + h.ID + "#2"
	waitFor(t, func() bool {
		return d.terms[extraID] != nil && d.terms[extraID].shellWriter() != nil && d.terms[extraID].attemptSettled.Load()
	})
	primaryKey := d.terms[h.ID].connKey
	extraKey := d.terms[extraID].connKey

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := d.app.Hub.SFTPKey(ctx, h.ID, primaryKey); err != nil {
		t.Fatal(err)
	}
	if _, err := d.app.Hub.SFTPKey(ctx, h.ID, extraKey); err != nil {
		t.Fatal(err)
	}
	if !d.app.Hub.StatusKey(h.ID, primaryKey).Connected || !d.app.Hub.StatusKey(h.ID, extraKey).Connected {
		t.Fatal("sessions did not each get an SFTP connection")
	}

	d.closeTabsNow([]workTab{d.tabs[1]})
	waitFor(t, func() bool { return d.terms[extraID] == nil })
	if d.app.Hub.StatusKey(h.ID, extraKey).Connected {
		t.Fatal("closing the second session left its SFTP connection open")
	}
	if !d.app.Hub.StatusKey(h.ID, primaryKey).Connected {
		t.Fatal("closing the second session disconnected the first session's SFTP")
	}
}

func TestSFTPPanelsAreScopedToSessions(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveHost(t, d.app, HostInput{Name: "session-files", Address: "10.0.0.45", Port: 22, AuthMode: AuthAuto})
	d.reloadHosts()
	extraID := "host:" + h.ID + "#2"
	d.terms[h.ID] = newTermState()
	d.terms[h.ID].shell = &sessionTestShell{}
	d.terms[extraID] = newTermState()
	d.terms[extraID].shell = &sessionTestShell{}
	d.ensureHostTab(h.ID)
	d.ensureTab(workTab{ID: extraID, Kind: "host", HostID: h.ID, Title: "session-files · 2", Session: extraID})
	d.current = h.ID
	d.currentSession = h.ID
	d.status[h.ID] = "connected"

	d.resetFilePanelForSession(h.ID, h.ID)
	d.filesLoaded = true
	d.filesDir = "/srv/primary"
	d.filesHome = "/srv"

	d.resetFilePanelForSession(extraID, h.ID)
	if d.filesLoaded || d.filesDir != "" {
		t.Fatalf("extra session inherited the primary directory: loaded=%v dir=%q", d.filesLoaded, d.filesDir)
	}
	if d.filesKey != sessionConnKey(h.ID, extraID) {
		t.Fatalf("extra session key = %q", d.filesKey)
	}
	d.filesLoaded = true
	d.filesDir = "/srv/extra"

	d.resetFilePanelForSession(h.ID, h.ID)
	if d.filesDir != "/srv/primary" || !d.filesLoaded {
		t.Fatalf("primary session directory was not restored: loaded=%v dir=%q", d.filesLoaded, d.filesDir)
	}
	if d.filesKey != sessionConnKey(h.ID, h.ID) {
		t.Fatalf("primary session key = %q", d.filesKey)
	}

	d.closeHostSessionTab(workTab{ID: extraID, Kind: "host", HostID: h.ID, Session: extraID})
	if _, ok := d.filePanels[extraID]; ok {
		t.Fatal("closing the extra session kept its SFTP panel snapshot")
	}
	if _, ok := d.filePanels[h.ID]; !ok {
		t.Fatal("closing the extra session removed the primary SFTP panel snapshot")
	}
}
