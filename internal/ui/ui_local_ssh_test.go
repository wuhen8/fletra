package ui

import (
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestParseLocalSSHCommand(t *testing.T) {
	cases := []struct {
		line  string
		host  string
		user  string
		port  int
		key   string
		proxy string
		ok    bool
	}{
		{"ssh root@10.0.0.5", "10.0.0.5", "root", 0, "", "", true},
		{"ssh -p 2222 deploy@db.example.com", "db.example.com", "deploy", 2222, "", "", true},
		{"ssh -p2222 deploy@db.example.com", "db.example.com", "deploy", 2222, "", "", true},
		{"ssh -i ~/.ssh/id_ed25519 -J bastion -o StrictHostKeyChecking=no root@10.0.0.5", "10.0.0.5", "root", 0, "~/.ssh/id_ed25519", "bastion", true},
		{"ssh -o User=deploy -o Port=2200 host", "host", "deploy", 2200, "", "", true},
		{"sudo ssh -T git@github.com", "github.com", "git", 0, "", "", true},
		{"/usr/bin/ssh [2001:db8::1]:2200", "2001:db8::1", "", 2200, "", "", true},
		{"ssh ssh://deploy@host.example.com:2200", "host.example.com", "deploy", 2200, "", "", true},
		{"ssh -v host uptime", "host", "", 0, "", "", true},
		{"sshd root@10.0.0.5", "", "", 0, "", "", false},
		{"echo ssh root@10.0.0.5", "", "", 0, "", "", false},
		{"ssh", "", "", 0, "", "", false},
	}
	for _, tc := range cases {
		got, ok := parseLocalSSHCommand(tc.line)
		if ok != tc.ok {
			t.Fatalf("%q ok=%v want %v", tc.line, ok, tc.ok)
		}
		if !tc.ok {
			continue
		}
		if got.Host != tc.host || got.User != tc.user || got.KeyPath != tc.key || got.ProxyJump != tc.proxy {
			t.Fatalf("%q parsed %+v", tc.line, got)
		}
		if tc.port == 0 {
			if got.HasPort {
				t.Fatalf("%q unexpectedly has port %d", tc.line, got.Port)
			}
		} else if !got.HasPort || got.Port != tc.port {
			t.Fatalf("%q port = %d/%v, want %d", tc.line, got.Port, got.HasPort, tc.port)
		}
	}
}

func TestLocalSSHCreatesTemporaryTarget(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ls := seedLocalSession(t, d)
	ls.Term.shell = &fakeTermWriter{}

	d.applyLocalSSHCommand(ls, "ssh -p 2222 deploy@db.example.com")
	if ls.HostID == "" || !d.isTempHost(ls.HostID) {
		t.Fatalf("target not temporary: %q", ls.HostID)
	}
	h, ok := d.host(ls.HostID)
	if !ok || h.Address != "db.example.com" || h.Port != 2222 || h.Username != "deploy" {
		t.Fatalf("summary = %+v ok=%v", h, ok)
	}
	if len(d.hosts) != 0 || len(d.app.Store.Hosts()) != 0 {
		t.Fatalf("temporary target polluted host list: d=%d store=%d", len(d.hosts), len(d.app.Store.Hosts()))
	}
	if d.sidePanel != sidePanelFiles {
		t.Fatalf("side panel = %q, want files", d.sidePanel)
	}
	if d.filesHost != ls.HostID {
		t.Fatalf("files host = %q, want %q", d.filesHost, ls.HostID)
	}
	if !d.tempTargetWaiting(h) {
		t.Fatal("target should wait for the terminal's ssh control socket")
	}
	if !strings.Contains(ls.Title, "db.example.com") {
		t.Fatalf("title = %q", ls.Title)
	}
}

func TestLocalSSHExitClearsTemporaryTarget(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ls := seedLocalSession(t, d)
	ls.Term.shell = &fakeTermWriter{}

	d.applyLocalSSHCommand(ls, "ssh root@10.0.0.5")
	id := ls.HostID
	if id == "" {
		t.Fatal("target not created")
	}
	d.applyLocalSSHCommand(ls, "exit")
	if ls.HostID != "" || d.isTempHost(id) {
		t.Fatalf("exit kept target %q temp=%v", ls.HostID, d.isTempHost(id))
	}
	if d.sidePanel != "" {
		t.Fatalf("side panel remained %q", d.sidePanel)
	}
	if h, ok := d.host(id); ok {
		t.Fatalf("target still visible: %+v", h)
	}
}

func TestLocalSSHCloseClearsTemporaryTarget(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ls := seedLocalSession(t, d)
	ls.Term.shell = &fakeTermWriter{}
	d.applyLocalSSHCommand(ls, "ssh root@10.0.0.5")
	id := ls.HostID
	d.closeLocalSession(ls.ID)
	if ls.HostID != "" || d.isTempHost(id) {
		t.Fatalf("close kept target %q temp=%v", ls.HostID, d.isTempHost(id))
	}
}

func TestLocalSSHSecondCommandReplacesTarget(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ls := seedLocalSession(t, d)
	ls.Term.shell = &fakeTermWriter{}
	d.applyLocalSSHCommand(ls, "ssh root@one.example.com")
	d.applyLocalSSHCommand(ls, "ssh -p 2200 deploy@two.example.com")
	if !d.isTempHost(ls.HostID) {
		t.Fatal("second command did not keep a temporary target")
	}
	h, _ := d.host(ls.HostID)
	if h.Address == "one.example.com" {
		t.Fatal("second command did not replace the first target")
	}
	if h.Address != "two.example.com" || h.Port != 2200 || h.Username != "deploy" {
		t.Fatalf("second target = %+v", h)
	}
}

func TestLocalSSHControlSocketReusesSSH(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ls := seedLocalSession(t, d)
	ls.Term.shell = &fakeTermWriter{}
	d.applyLocalSSHCommand(ls, "ssh root@10.0.0.5")
	h := mustHost(t, d, ls.HostID)
	if !d.tempTargetWaiting(h) {
		t.Fatal("expected the panel to wait for ssh")
	}
	d.app.Store.SetTempControl(ls.HostID, "/tmp/ssh-control.sock")
	if d.tempTargetWaiting(h) {
		t.Fatal("control socket did not satisfy the temporary target")
	}
}

func mustHost(t *testing.T, d *desk, id string) HostSummary {
	t.Helper()
	h, ok := d.host(id)
	if !ok {
		t.Fatalf("host %q missing", id)
	}
	return h
}

func TestLocalSSHViewAndKeyboard(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ls := seedLocalSession(t, d)
	w := &fakeTermWriter{}
	ls.Term.shell = w
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
	tt.MoveTo(ui.Point{X: 700, Y: 350})
	if tt.Cursor() != s.CursorText {
		t.Fatalf("terminal cursor = %v, want text cursor", tt.Cursor())
	}
	tt.Type("ssh -p 2200 deploy@db.example.com")
	tt.Key(0, ui.KeyEnter)
	frameT(d, tt)
	if ls.HostID == "" {
		t.Fatalf("typing ssh did not create target; terminal got %q", w.String())
	}
	for _, want := range []string{"临时 SSH", "SFTP", "主机概况", "db.example.com"} {
		if !tt.HasText(want) {
			t.Fatalf("view missing %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText("关联主机") {
		t.Fatalf("temporary target still offers saved-host picker: %v", tt.Texts())
	}
}

func TestUILocalSSHFilesShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ls := seedLocalSession(t, d)
	ls.Term.shell = &fakeTermWriter{}
	ls.Term.emu.WriteString("$ ssh root@10.0.0.5\r\nroot@10.0.0.5's password: \r\nWelcome to Ubuntu 24.04 LTS\r\nroot@prod-web:~# ")
	d.applyLocalSSHCommand(ls, "ssh root@10.0.0.5")
	d.filesHost = ls.HostID
	d.filesLoaded = true
	d.filesDir = "/root"
	d.filesHome = "/root"
	d.filesParent = "/"
	d.files = []FileEntry{
		{Name: "app", Path: "/root/app", Mode: "drwxr-xr-x", ModTime: time.Now()},
		{Name: "notes.txt", Path: "/root/notes.txt", Size: 128, Mode: "-rw-r--r--", ModTime: time.Now()},
	}
	d.sidePanel = sidePanelFiles
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-local-ssh-files.png", tt)
}

func TestUILocalSSHAuthPromptShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ls := seedLocalSession(t, d)
	ls.Term.shell = &fakeTermWriter{}
	ls.Term.emu.WriteString("$ ssh root@10.0.0.5\r\nroot@10.0.0.5's password: \r\n")
	d.applyLocalSSHCommand(ls, "ssh root@10.0.0.5")
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-local-temp-target.png", tt)
}

func TestUIEnglishLocalSSH(t *testing.T) {
	d := newEnglishShotDesk(t)
	defer d.app.Close()
	ls := seedLocalSession(t, d)
	ls.Term.shell = &fakeTermWriter{}
	ls.Term.emu.WriteString("$ ssh root@10.0.0.5\r\nroot@10.0.0.5's password: \r\n")
	d.applyLocalSSHCommand(ls, "ssh root@10.0.0.5")
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-en-local-ssh.png", tt)
	assertNoHan(t, "English local SSH", tt.Texts())
}

func TestTerminalSearchAndLink(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ls := seedLocalSession(t, d)
	ts := ls.Term
	ts.emu.WriteString("visit https://example.com/docs now\r\nneedle one\r\nneedle two\r\n")
	ts.search.active = true
	ts.search.query = "needle"
	ts.rebuildSearch()
	if len(ts.search.matches) < 2 {
		t.Fatalf("matches = %d", len(ts.search.matches))
	}
	if ok, _ := ts.searchAt(ts.search.matches[0].line, ts.search.matches[0].startCol); !ok {
		t.Fatal("match cell not highlighted")
	}
	text, cols := termLineParts(ts, 0)
	idx := strings.Index(text, "https")
	if idx < 0 {
		t.Fatalf("line text %q", text)
	}
	pos := termPos{line: 0, x: cols[idx]}
	if link := termLinkAt(ts, pos); link != "https://example.com/docs" {
		t.Fatalf("link = %q", link)
	}
}

func TestTerminalSearchStepWraps(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts := seedLocalSession(t, d).Term
	ts.emu.WriteString("alpha\r\nalpha\r\nalpha\r\n")
	ts.search.query = "alpha"
	ts.rebuildSearch()
	if len(ts.search.matches) != 3 {
		t.Fatalf("matches = %d", len(ts.search.matches))
	}
	ts.selectSearch(0, true)
	ts.searchStep(false)
	if ts.search.index != 2 {
		t.Fatalf("next wrapped to %d", ts.search.index)
	}
	ts.searchStep(true)
	if ts.search.index != 0 {
		t.Fatalf("previous wrapped to %d", ts.search.index)
	}
}

func TestSplitViewIncludesLocalTerminal(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ls := seedLocalSession(t, d)
	ls.Term.shell = &fakeTermWriter{}
	h := HostSummary{ID: "host-1", Name: "prod", Protocol: ProtocolSSH, Address: "10.0.0.5", Port: 22}
	d.hosts = append(d.hosts, h)
	d.ensureHostTab(h.ID)
	d.termFocus = "local"
	d.currentLocal = ls.ID
	d.openTermsView()
	if d.screen != screenTerms {
		t.Fatalf("screen = %q", d.screen)
	}
	if got := len(d.terminalTabs()); got != 2 {
		t.Fatalf("tabs = %d", got)
	}
	if d.activeTabID() != ls.ID {
		t.Fatalf("active tab = %q, want %q", d.activeTabID(), ls.ID)
	}
}

func TestTransferQueueOrder(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := HostSummary{ID: "host-1", Name: "prod", Port: 22}
	d.transfers = []*transferTask{
		{ID: 1, Kind: transferUpload, HostID: h.ID, Title: "a", Status: transferDone},
		{ID: 2, Kind: transferUpload, HostID: h.ID, Title: "b", Status: transferFailed},
	}
	d.clearFinishedTransfers()
	if len(d.transfers) != 0 {
		t.Fatalf("finished tasks kept: %+v", d.transfers)
	}
	d.transfers = append(d.transfers, &transferTask{ID: 3, Kind: transferUpload, HostID: h.ID, Title: "c", Status: transferRunning})
	d.transferRunning = true
	d.removeTransfer(d.transfers[0])
	if len(d.transfers) != 1 {
		t.Fatal("running task should not be removable")
	}
}

func TestTempHostPasswordClearedOnClose(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ls := seedLocalSession(t, d)
	ls.Term.shell = &fakeTermWriter{}
	d.applyLocalSSHCommand(ls, "ssh root@10.0.0.5")
	id := ls.HostID
	d.app.Store.SetTempPassword(id, "secret")
	d.closeLocalSession(ls.ID)
	if d.app.Store.TempPassword(id) != "" {
		t.Fatal("temporary password survived close")
	}
}

func TestLocalSSHCommandTitle(t *testing.T) {
	target := localSSHTarget{Host: "db.example.com", User: "deploy", Port: 2222, HasPort: true}
	if got := target.display(); got != "deploy@db.example.com:2222" {
		t.Fatalf("display = %q", got)
	}
	if got := target.display(); got == "" {
		t.Fatal("empty display")
	}
}
