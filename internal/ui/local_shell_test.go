package ui

import (
	"bytes"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/localshell"
)

func TestLocalShellInteractive(t *testing.T) {
	sh, err := localshell.StartLocalShellSpec(localshell.Choice{Path: "/bin/sh", Args: []string{"-i"}}, 80, 24)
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
	// Opening a local session asks for the terminal focus; the view focuses
	// once on that request instead of on every rebuild.
	ls.Term.wantFocus = true
	d.ensureLocalTab(ls.ID, ls.Title)
	return ls
}

func TestNativeLocalTerminalView(t *testing.T) {
	d := newTestDesk(t)
	ls := seedLocalSession(t, d)
	ls.Term.emu.WriteString("$ echo local terminal\r\nlocal terminal\r\n$ ")
	ls.Term.shell = &fakeTermWriter{}

	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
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
	tt.Press(ui.Point{X: 600, Y: 300}, 0)
	frameT(d, tt)
	tt.Release(ui.Point{X: 600, Y: 300})
	frameT(d, tt)
	d.closeLocalTerminal()
}

func TestTerminalTakesText(t *testing.T) {
	d := newTestDesk(t)
	ls := seedLocalSession(t, d)
	w := &fakeTermWriter{}
	ls.Term.shell = w

	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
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
	d.app.Hub.SetHostKeyPrompt(autoHostKeyPrompt)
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
		path := localshell.LocalShellSpecFor(name).Path
		if path == "" {
			t.Fatalf("%s resolved to an empty path", name)
		}
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			t.Fatalf("%s resolved to %q: %v", name, path, err)
		}
	}
	if got, want := localshell.LocalShellSpecFor("unknown-shell").Path, localshell.LocalShellPath(); got != want {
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

func TestLocalShellStartsAtMeasuredGrid(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses /bin/sh and stty")
	}
	d := newTestDesk(t)
	d.settings.LocalShell = "sh"
	d.bottomPanel = ""
	d.openLocalTerminal()
	ls := d.currentLocalSession()
	if ls == nil || ls.Term == nil {
		t.Fatal("openLocalTerminal did not create a local session")
	}
	if !ls.WaitLayout || !ls.Starting {
		t.Fatalf("local shell started before layout: wait=%v starting=%v", ls.WaitLayout, ls.Starting)
	}
	if d.localSessionRunning(ls) {
		t.Fatal("local shell spawned before its terminal was laid out")
	}

	// A narrow tester window makes the real grid much smaller than the old
	// fixed 100x32 fallback. The PTY must start at the measured grid instead
	// of starting at 100 columns and resizing afterwards (which made zsh's
	// PROMPT_SP marker wrap and leave a stray "%" line at startup).
	tt := ui.NewTester(d.rootView, 520, 380)
	frameT(d, tt)
	cols, rows := ls.Term.geom.cols, ls.Term.geom.rows
	if cols < 20 || rows < 5 || cols >= termCols {
		t.Fatalf("measured grid = %dx%d, want a narrow window below %dx%d", cols, rows, termCols, termRows)
	}
	deadline := time.Now().Add(4 * time.Second)
	for !d.localSessionRunning(ls) && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if !d.localSessionRunning(ls) {
		t.Fatalf("local shell did not start after layout: err=%q", ls.Err)
	}

	d.writeTerm(ls.Term, []byte("stty size\n"))
	want := fmt.Sprintf("%d %d", rows, cols)
	var screen string
	deadline = time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		d.uiMu.Lock()
		screen = ls.Term.emu.String()
		d.uiMu.Unlock()
		if strings.Contains(screen, want) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(screen, want) {
		d.closeAllLocalTerminals()
		t.Fatalf("PTY grid did not match measured %dx%d (want stty output %q): %q", cols, rows, want, screen)
	}
	d.closeAllLocalTerminals()
}

func TestLocalShellForegroundBusyTracksCommand(t *testing.T) {
	sh, err := localshell.StartLocalShellSpec(localshell.Choice{Path: "/bin/sh", Args: []string{"-i"}}, 80, 24)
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
	tt := ui.NewTester(d.rootView, 1200, 800)
	frameT(d, tt)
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
