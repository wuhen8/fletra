package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestLocalShellInteractive(t *testing.T) {
	sh, err := StartLocalShell("/bin/sh", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer sh.Close()

	var mu sync.Mutex
	var out bytes.Buffer
	backlog := sh.AttachOutput(func(data []byte) {
		mu.Lock()
		out.Write(data)
		mu.Unlock()
	})
	mu.Lock()
	out.Write(backlog)
	mu.Unlock()

	if err := sh.Resize(120, 40); err != nil {
		t.Fatalf("resize: %v", err)
	}
	if err := sh.Write([]byte("printf 'FLETRA_LOCAL_OK\\n'\n")); err != nil {
		t.Fatalf("write: %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		got := out.String()
		mu.Unlock()
		if strings.Contains(got, "FLETRA_LOCAL_OK") {
			if sh.ShellName() != "sh" {
				t.Fatalf("shell name = %q", sh.ShellName())
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	mu.Lock()
	got := out.String()
	mu.Unlock()
	t.Fatalf("local shell output did not contain marker: %q", got)
}

type fakeTermWriter struct {
	mu   sync.Mutex
	data bytes.Buffer
}

func (w *fakeTermWriter) Write(data []byte) error {
	w.mu.Lock()
	w.data.Write(data)
	w.mu.Unlock()
	return nil
}

func (w *fakeTermWriter) Resize(int, int) error { return nil }

func (w *fakeTermWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.data.String()
}

func seedLocalSession(t *testing.T, d *desk) *localSession {
	t.Helper()
	ls := d.addLocalSession()
	d.currentLocal = ls.ID
	d.screen = screenLocal
	ls.ShellPath = "/bin/sh"
	ls.Term = newTermState()
	d.ensureLocalTab(ls.ID, ls.Title)
	return ls
}

func TestNativeLocalTerminalView(t *testing.T) {
	d := newTestDesk(t)
	ls := seedLocalSession(t, d)
	ls.Term.emu.WriteString("$ echo local terminal\r\nlocal terminal\r\n$ ")
	ls.Term.shell = &fakeTermWriter{}

	tt := ui.NewTester(d.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("终端区域") || !tt.HasText("本地终端") {
		t.Fatalf("local terminal view missing: %q", tt.Texts())
	}
	if tt.HasText("本地 PTY") || tt.HasText("直接输入 · Enter 执行") || tt.HasText("当前电脑") {
		t.Fatalf("local terminal still has its old chrome: %q", tt.Texts())
	}
	if !tt.HasText("展开命令输入") {
		t.Fatal("local terminal is missing the shared bottom dock")
	}
	if ls.Term.geom.cols < 80 || ls.Term.geom.rows < 10 {
		t.Fatalf("local terminal grid did not fit: %+v", ls.Term.geom)
	}
	if tt.Image() == nil {
		t.Fatal("no local terminal frame")
	}
	tt.Press(600, 300)
	tt.Frame()
	tt.Release(600, 300)
	tt.Frame()
	d.closeLocalTerminal()
}

func TestTerminalTakesText(t *testing.T) {
	d := newTestDesk(t)
	ls := seedLocalSession(t, d)
	w := &fakeTermWriter{}
	ls.Term.shell = w

	tt := ui.NewTester(d.view, 1200, 800)
	tt.Frame()
	active, _ := tt.TextInputActive()
	if !active {
		t.Fatal("terminal did not enable text input")
	}
	tt.Type("echo hello")
	if got := w.String(); got != "echo hello" {
		t.Fatalf("terminal received %q", got)
	}
}

// termSnapshot reads UI-owned terminal state under the same lock used by
// windowless updates and rendering.
func termSnapshot(d *desk, session string) (connected bool, errText, screen, status string) {
	d.uiMu.Lock()
	defer d.uiMu.Unlock()
	ts := d.termForSession(session)
	if ts == nil {
		return false, "", "", d.status[d.sessionHost(session)]
	}
	return ts.shellWriter() != nil, ts.err, ts.emu.String(), d.status[d.sessionHost(session)]
}

func TestNativeTerminalConnectsSSH(t *testing.T) {
	srv := startTestSSH(t, "pw")
	dir := t.TempDir()
	app, err := NewApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{
		Username: "tester", Password: "pw", PasswordChanged: true,
	})
	host := saveHost(t, app, HostInput{Name: "ui-ssh", Address: "127.0.0.1", Port: srv.port()})
	d, err := newDesk(dir)
	if err != nil {
		t.Fatal(err)
	}
	d.app.hub.SetHostKeyPrompt(autoHostKeyPrompt)
	d.openTerminal(host.ID)
	deadline := time.Now().Add(5 * time.Second)
	session := d.sessionForHost(host.ID)
	for time.Now().Before(deadline) {
		connected, errText, _, _ := termSnapshot(d, session)
		if errText != "" {
			t.Fatalf("connect error: %s", errText)
		}
		if connected {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	connected, errText, _, status := termSnapshot(d, session)
	if !connected {
		t.Fatalf("shell not connected; status=%q err=%q", status, errText)
	}
	ts := d.termFor(host.ID)
	d.writeTerm(ts, []byte("echo UI_SSH_OK\n"))
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, _, screen, _ := termSnapshot(d, session)
		if strings.Contains(screen, "UI_SSH_OK") {
			d.disconnectHost(host.ID)
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	_, _, screen, _ := termSnapshot(d, session)
	t.Fatalf("ssh terminal output missing: %q", screen)
}

func TestSendCommandToLocalTerminal(t *testing.T) {
	d := newTestDesk(t)
	ls := seedLocalSession(t, d)
	w := &recordingTermWriter{}
	ls.Term.shell = w
	d.commandTarget = "all" // all targets now include local terminals too
	d.sendCommandLine("pwd", ls.ID)
	if w.text() != "pwd\r" {
		t.Fatalf("local command = %q", w.text())
	}
	if d.commandText != "" {
		t.Fatalf("command input not cleared: %q", d.commandText)
	}
}

func TestLocalShellPreference(t *testing.T) {
	for _, name := range []string{"bash", "sh"} {
		path := LocalShellPathFor(name)
		if path == "" {
			t.Fatalf("%s resolved to an empty path", name)
		}
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			t.Fatalf("%s resolved to %q: %v", name, path, err)
		}
	}
	if got, want := LocalShellPathFor("unknown-shell"), LocalShellPath(); got != want {
		t.Fatalf("unknown preference = %q, want system shell %q", got, want)
	}
	if localShellValue(localShellLabel("zsh")) != "zsh" {
		t.Fatal("shell setting round-trip failed")
	}
	if localShellValue(localShellLabel("")) != "" {
		t.Fatal("system default should persist as empty")
	}
}

func TestSendCommandToAllTargetsIncludesLocal(t *testing.T) {
	d := newTestDesk(t)
	d.ensureHostTab("a")
	hostWriter := &recordingTermWriter{}
	d.termFor("a").shell = hostWriter
	ls := seedLocalSession(t, d)
	localWriter := &recordingTermWriter{}
	ls.Term.shell = localWriter

	d.commandTarget = "all"
	d.sendCommandLine("uptime", "a")
	if hostWriter.text() != "uptime\r" {
		t.Fatalf("host got %q", hostWriter.text())
	}
	if localWriter.text() != "uptime\r" {
		t.Fatalf("local got %q", localWriter.text())
	}
	if !ttContainsAllTarget(d.openTerminalIDs(), "a", ls.ID) {
		t.Fatalf("all targets = %v", d.openTerminalIDs())
	}
}

func ttContainsAllTarget(ids []string, want ...string) bool {
	seen := map[string]bool{}
	for _, id := range ids {
		seen[id] = true
	}
	for _, id := range want {
		if !seen[id] {
			return false
		}
	}
	return true
}

func TestLocalTerminalSyncsInTiles(t *testing.T) {
	d := newTestDesk(t)
	d.ensureHostTab("a")
	d.ensureHostTab("b")
	hostA, hostB := &recordingTermWriter{}, &recordingTermWriter{}
	d.termFor("a").shell, d.termFor("b").shell = hostA, hostB
	ls := seedLocalSession(t, d)
	localWriter := &recordingTermWriter{}
	ls.Term.shell = localWriter

	d.termViewMode = "tiles"
	d.openTermsView()
	d.settings.SyncTerminalInput = true
	d.writeTerm(ls.Term, []byte("pwd\r"))
	if hostA.text() != "pwd\r" || hostB.text() != "pwd\r" || localWriter.text() != "pwd\r" {
		t.Fatalf("local-to-tiled sync: a=%q b=%q local=%q", hostA.text(), hostB.text(), localWriter.text())
	}
}

func envValue(env []string, key string) (string, bool) {
	for _, kv := range env {
		k, v, ok := strings.Cut(kv, "=")
		if ok && k == key {
			return v, true
		}
	}
	return "", false
}

func TestLocalShellEnvLoadsLoginProfile(t *testing.T) {
	home := t.TempDir()
	profile := filepath.Join(home, ".profile")
	if err := os.WriteFile(profile, []byte("export FLETRA_LOGIN_MARK=from-profile\nexport PATH=\"$HOME/fletra-bin:$PATH\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", "/usr/bin:/bin")

	env := localShellEnv("/bin/sh")
	if got, _ := envGet(env, "FLETRA_LOGIN_MARK"); got != "from-profile" {
		t.Fatalf("login profile marker = %q, env=%v", got, env)
	}
	if path, _ := envGet(env, "PATH"); !strings.Contains(path, filepath.Join(home, "fletra-bin")) {
		t.Fatalf("login profile PATH = %q", path)
	}
}

func TestLocalShellEnvKeepsSSHWrapperFirst(t *testing.T) {
	env := localShellEnv("/bin/sh",
		"FLETRA_REAL_SSH=/usr/bin/ssh",
		"FLETRA_WRAPPER_BIN=/tmp/fletra-wrapper",
	)
	path, _ := envGet(env, "PATH")
	if !strings.HasPrefix(path, "/tmp/fletra-wrapper:") {
		t.Fatalf("wrapper is not first in PATH: %q", path)
	}
	if _, ok := envGet(env, "FLETRA_WRAPPER_BIN"); ok {
		t.Fatal("FLETRA_WRAPPER_BIN should not remain in the shell environment")
	}
}

func TestMergeEnvLastValueWins(t *testing.T) {
	env := mergeEnv([]string{"PATH=/old", "A=1"}, []string{"A=2", "PATH=/new"})
	if got, _ := envGet(env, "A"); got != "2" {
		t.Fatalf("A = %q", got)
	}
	if got, _ := envGet(env, "PATH"); got != "/new" {
		t.Fatalf("PATH = %q", got)
	}
	if len(env) != 2 {
		t.Fatalf("duplicate keys survived: %v", env)
	}
}

func TestLocalShellEnvForcesUTF8Locale(t *testing.T) {
	env := normalizeLocalShellEnv([]string{
		"PATH=/bin", "LANG=C", "LC_ALL=C", "LC_CTYPE=C", "TERM=dumb",
	}, "/bin/sh")
	if _, ok := envValue(env, "LC_ALL"); ok {
		t.Fatal("non-UTF-8 LC_ALL should be removed")
	}
	if v, ok := envValue(env, "LC_CTYPE"); !ok || v != localShellUTF8CType() {
		t.Fatalf("LC_CTYPE = %q ok=%v, want %q", v, ok, localShellUTF8CType())
	}
	if v, _ := envValue(env, "LANG"); v != localShellUTF8Lang() {
		t.Fatalf("LANG = %q, want %q", v, localShellUTF8Lang())
	}
	if v, _ := envValue(env, "TERM"); v != "xterm-256color" {
		t.Fatalf("TERM = %q", v)
	}
}

func TestLocalShellEnvKeepsUTF8AndDropsCTypeOverride(t *testing.T) {
	env := normalizeLocalShellEnv([]string{
		"PATH=/bin", "LANG=zh_CN.UTF-8", "LC_CTYPE=C",
	}, "/bin/sh")
	if v, ok := envValue(env, "LC_CTYPE"); !ok || v != localShellUTF8CType() {
		t.Fatalf("LC_CTYPE = %q ok=%v, want UTF-8 fallback", v, ok)
	}
	if v, _ := envValue(env, "LANG"); v != "zh_CN.UTF-8" {
		t.Fatalf("LANG = %q", v)
	}
}

func TestLocalShellEnvKeepsUTF8LCAll(t *testing.T) {
	env := normalizeLocalShellEnv([]string{
		"LC_ALL=en_US.UTF-8", "LC_CTYPE=C",
	}, "/bin/sh")
	if v, _ := envValue(env, "LC_ALL"); v != "en_US.UTF-8" {
		t.Fatalf("LC_ALL = %q", v)
	}
	if _, ok := envValue(env, "LC_CTYPE"); ok {
		t.Fatal("non-UTF-8 LC_CTYPE should be removed")
	}
}

func TestLocalShellForegroundBusyTracksCommand(t *testing.T) {
	sh, err := StartLocalShell("/bin/sh", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer sh.Close()
	if sh.ForegroundBusy() {
		t.Fatal("new shell at its prompt should not count as busy")
	}
	if err := sh.Write([]byte("sleep 2\n")); err != nil {
		t.Fatal(err)
	}
	busyDeadline := time.Now().Add(2 * time.Second)
	for !sh.ForegroundBusy() && time.Now().Before(busyDeadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !sh.ForegroundBusy() {
		t.Fatal("foreground sleep was not detected")
	}
	idleDeadline := time.Now().Add(4 * time.Second)
	for sh.ForegroundBusy() && time.Now().Before(idleDeadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if sh.ForegroundBusy() {
		t.Fatal("shell stayed busy after sleep exited")
	}
}

func TestTerminalSendsArrowKeys(t *testing.T) {
	d := newTestDesk(t)
	ls := seedLocalSession(t, d)
	w := &fakeTermWriter{}
	ls.Term.shell = w
	tt := ui.NewTester(d.view, 1200, 800)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	if got := w.String(); got != "\x1b[B" && got != "\x1bOB" {
		t.Fatalf("down arrow sent %q", got)
	}

	// Claude Code pushes Kitty flags 5 before its dialogs. Functional keys
	// must keep their CSI 1;mods B form; CSI 57353u is ignored by Claude.
	ls.Term.emu.WriteString("\x1b[<u\x1b[>5u\x1b[>4;2m")
	w.data.Reset()
	tt.Key(0, ui.KeyDown)
	if got := w.String(); got != "\x1b[1;1B" {
		t.Fatalf("kitty down arrow sent %q", got)
	}
}
