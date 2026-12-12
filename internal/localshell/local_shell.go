package localshell

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	gopty "github.com/aymanbagabas/go-pty"

	"github.com/wuhen8/fletra/internal/i18n"
)

// LocalShell is an interactive shell running on this machine through a
// pseudo-terminal. It intentionally has no SSH dependency: the UI can use the
// same terminal renderer for both.
//
// The terminal core (buffer, output pump, close callbacks and lifecycle) is
// shared by every OS. The only platform-specific pieces are process cleanup,
// foreground-job detection and the PTY implementation itself: Unix PTYs and
// Windows ConPTY both come from go-pty.
type LocalShell struct {
	ID   string
	Path string

	pty gopty.Pty
	cmd *gopty.Cmd
	pid int
	//lint:ignore U1000 Windows keeps the Job Object in these; Unix has none
	job atomic.Uintptr
	//lint:ignore U1000 assigned and read only on Windows
	jobReady atomic.Bool
	//lint:ignore U1000 Windows serializes Job Object cleanup
	jobMu   sync.Mutex
	closed  atomic.Bool
	closing atomic.Bool
	done    chan struct{}
	waitCh  chan error

	opMu      sync.RWMutex
	closeOnce sync.Once
	closeNote sync.Once

	mu       sync.Mutex
	backlog  []byte
	output   func([]byte)
	onClosed func(string)
}

var localShellSeq atomic.Uint64
var liveLocalShells sync.Map // map[*LocalShell]struct{}

const localLoginEnvMarker = "FLETRA_LOGIN_ENV"

var localLoginEnvCache sync.Map // map[string][]string

const localBacklogLimit = 256 << 10

// LocalShellPath picks the user's login shell. SHELL normally points at the
// shell the user chose; the fallbacks cover GUI launches with a sparse
// environment. Windows has no SHELL convention, so COMSPEC/cmd.exe is the
// equivalent default.
func LocalShellPath() string {
	if runtime.GOOS == "windows" {
		return localShellDefaultWindows()
	}
	if shell := strings.TrimSpace(os.Getenv("SHELL")); shell != "" {
		if p, err := exec.LookPath(shell); err == nil {
			return p
		}
		if info, err := os.Stat(shell); err == nil && !info.IsDir() && info.Mode()&0111 != 0 {
			return shell
		}
	}
	for _, p := range []string{"/bin/zsh", "/bin/bash", "/bin/sh"} {
		if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Mode()&0111 != 0 {
			return p
		}
	}
	return "/bin/sh"
}

// LocalShellPathFor resolves the executable for a preferred shell. An empty
// or unknown preference keeps the system login shell, so an install without
// the requested shell still opens a usable terminal.
func LocalShellPathFor(preferred string) string {
	return LocalShellSpecFor(preferred).Path
}

// StartWithArgs is the single launch path used by both legacy
// callers that only know a path and the settings page that has a scanned
// shell specification.
func StartWithArgs(path string, args []string, cols, rows int, extraEnv ...string) (*LocalShell, error) {
	if path == "" {
		path = LocalShellPath()
	}
	if cols < 2 {
		cols = 80
	}
	if rows < 2 {
		rows = 24
	}
	p, err := gopty.New()
	if err != nil {
		return nil, fmt.Errorf(i18n.L("启动本地终端失败：%w"), err)
	}
	// go-pty sets the size before the child starts, which matters for shells
	// that query the terminal geometry during startup (PowerShell included).
	_ = p.Resize(cols, rows)
	cmd := p.Command(path, args...)
	cmd.Env = localShellEnv(path, extraEnv...)
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		cmd.Dir = home
	}
	if err := cmd.Start(); err != nil {
		_ = p.Close()
		return nil, fmt.Errorf(i18n.L("启动本地终端失败：%w"), err)
	}

	// The parent's copy of the Unix slave must be closed after the child has
	// inherited it; otherwise the master never reaches EOF when the shell
	// exits. On Windows the ConPTY owns the console handles and has no slave.
	if u, ok := p.(gopty.UnixPty); ok {
		_ = u.Slave().Close()
	}

	id := "local_" + fmt.Sprint(localShellSeq.Add(1))
	sh := &LocalShell{
		ID: id, Path: path, pty: p, cmd: cmd, pid: cmd.Process.Pid,
		done:   make(chan struct{}),
		waitCh: make(chan error, 1),
	}
	liveLocalShells.Store(sh, struct{}{})
	// A Job Object makes sure PowerShell/cmd children and any command they
	// spawn are terminated together. Failure is non-fatal: close falls back
	// to taskkill /T, and the terminal itself still works.
	_ = localShellAfterStart(sh)
	go sh.waitProcess()
	go sh.pump()
	return sh, nil
}

// StartLocalShell launches an interactive shell from a path alone. The
// settings page uses StartLocalShellSpec so Git Bash, Nushell and WSL can
// carry their own startup arguments.
func StartLocalShell(path string, cols, rows int, extraEnv ...string) (*LocalShell, error) {
	if path == "" {
		path = LocalShellPath()
	}
	return StartWithArgs(path, localShellStartArgs(path), cols, rows, extraEnv...)
}

func StartLocalShellSpec(spec Choice, cols, rows int, extraEnv ...string) (*LocalShell, error) {
	if spec.Path == "" {
		spec = LocalShellSpecFor("")
	}
	return StartWithArgs(spec.Path, spec.Args, cols, rows, extraEnv...)
}

// waitProcess reaps the child exactly once. The PTY reader keeps draining the
// tail; if a background process inherited the console and keeps the master
// open, closing it after a short grace period prevents a stuck tab.
func (s *LocalShell) waitProcess() {
	err := s.cmd.Wait()
	s.waitCh <- err
	time.AfterFunc(500*time.Millisecond, func() {
		if !s.closed.Load() {
			_ = s.pty.Close()
		}
	})
}

// localShellEnv starts from the environment a login shell would see, then
// applies per-session variables and keeps the temporary ssh wrapper first in
// PATH. Capturing the login environment separately is what makes Homebrew,
// pyenv, Go, and other profile exports match Terminal.app even though Fletra
// itself was launched by Finder with launchd's minimal environment.
func localShellEnv(shell string, extraEnv ...string) []string {
	env := mergeEnv(localLoginEnv(shell), extraEnv)
	env = applyLocalWrapperPath(env)
	env = NormalizeEnv(env, shell)
	if path, _ := envGet(env, "PATH"); path == "" {
		env = append(env, "PATH="+localShellFallbackPath())
	}
	return env
}

// localLoginEnv is cached per shell and home directory. A GUI app cannot make
// its child shell read ~/.zprofile by inheritance alone; running one short
// login shell to export the profile environment is the only portable way to
// get the same PATH and exported variables as Terminal.app. The cache is
// intentionally process-lifetime: profile edits take effect after restart.
func localLoginEnv(shell string) []string {
	if len(localShellLoginArgs(shell)) == 0 {
		return cloneEnv(os.Environ())
	}
	home, _ := os.UserHomeDir()
	cacheKey := shell + "\x00" + home
	if cached, ok := localLoginEnvCache.Load(cacheKey); ok {
		return cloneEnv(cached.([]string))
	}
	env, ok := captureLoginShellEnv(shell, 2*time.Second)
	if !ok {
		env = os.Environ()
	}
	localLoginEnvCache.Store(cacheKey, cloneEnv(env))
	return cloneEnv(env)
}

func captureLoginShellEnv(shell string, timeout time.Duration) ([]string, bool) {
	args := append(localShellLoginArgs(shell), "-c", "printf '"+localLoginEnvMarker+"\\0'; env -0")
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, shell, args...)
	cmd.Env = NormalizeEnv(os.Environ(), shell)
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		cmd.Dir = home
	}
	cmd.Stderr = io.Discard
	out, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	marker := []byte(localLoginEnvMarker + "\x00")
	idx := bytes.Index(out, marker)
	if idx < 0 {
		return nil, false
	}
	records := bytes.Split(out[idx+len(marker):], []byte{0})
	env := make([]string, 0, len(records))
	for _, record := range records {
		key, _, ok := strings.Cut(string(record), "=")
		if !ok || key == "" || key == "_" || strings.ContainsAny(key, " \t\r\n") {
			continue
		}
		env = append(env, string(record))
	}
	if len(env) == 0 {
		return nil, false
	}
	return env, true
}

// localShellLoginArgs and localShellStartArgs deliberately differ. The login
// helper only needs to run startup files; the visible PTY shell stays
// interactive but non-login so its PATH order is not rewritten by path_helper.
func localShellLoginArgs(path string) []string {
	if isLoginCapableShell(path) {
		return []string{"-l"}
	}
	return nil
}

func localShellStartArgs(path string) []string {
	base := strings.ToLower(strings.TrimSuffix(filepath.Base(path), ".exe"))
	if runtime.GOOS == "windows" {
		switch base {
		case "cmd":
			// cmd defaults to the OEM code page; native tools that write bytes
			// (ipconfig, old CLI utilities) then produce mojibake in a UTF-8
			// terminal. Switching the child console to 65001 fixes those tools
			// without changing the user's system-wide setting.
			return []string{"/K", "chcp 65001 >nul"}
		case "powershell", "pwsh":
			// -NoExit is unnecessary without a -Command argument, and
			// -ExecutionPolicy Bypass would override the user's policy. Keep
			// profile loading on the policy Windows already configured.
			return []string{"-NoLogo"}
		case "bash":
			// Git Bash needs its login profile to construct the MSYS PATH;
			// plain -i starts in the Windows PATH and looks broken.
			return []string{"--login"}
		case "nu":
			return nil
		case "wsl":
			return []string{"--cd", "~"}
		}
	}
	if isWindowsPowerShell(path) {
		// -NoLogo keeps the first screen clean while preserving interactive
		// profile loading, which is what Windows users expect from a shell.
		return []string{"-NoLogo"}
	}
	if isLoginCapableShell(path) {
		return []string{"-i"}
	}
	return nil
}

func isLoginCapableShell(path string) bool {
	switch strings.ToLower(strings.TrimSuffix(filepath.Base(path), ".exe")) {
	case "zsh", "bash", "sh", "dash", "ksh", "ksh93", "mksh", "yash", "fish", "tcsh", "csh":
		return true
	}
	return false
}

func isWindowsPowerShell(path string) bool {
	switch strings.ToLower(strings.TrimSuffix(filepath.Base(path), ".exe")) {
	case "powershell", "pwsh":
		return true
	}
	return false
}

func mergeEnv(base, overlay []string) []string {
	order := make([]string, 0, len(base)+len(overlay))
	values := make(map[string]string, len(base)+len(overlay))
	for _, kv := range append(base, overlay...) {
		key, value, ok := strings.Cut(kv, "=")
		if !ok || key == "" {
			continue
		}
		if _, seen := values[key]; !seen {
			order = append(order, key)
		}
		values[key] = value
	}
	out := make([]string, 0, len(order))
	for _, key := range order {
		out = append(out, key+"="+values[key])
	}
	return out
}

func envGet(env []string, key string) (string, bool) {
	for _, kv := range env {
		k, v, ok := strings.Cut(kv, "=")
		if ok && k == key {
			return v, true
		}
	}
	return "", false
}

func applyLocalWrapperPath(env []string) []string {
	bin, ok := envGet(env, "FLETRA_WRAPPER_BIN")
	if !ok || bin == "" {
		return env
	}
	path, _ := envGet(env, "PATH")
	if path == "" {
		path = localShellFallbackPath()
	}
	env = mergeEnv(env, []string{"PATH=" + bin + string(os.PathListSeparator) + path})
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if key, _, ok := strings.Cut(kv, "="); ok && key == "FLETRA_WRAPPER_BIN" {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func cloneEnv(env []string) []string {
	return append([]string(nil), env...)
}

// normalizeLocalShellEnv keeps the shell in a UTF-8 character locale. Apps
// launched from Finder on macOS can inherit no LANG or LC_CTYPE at all; then
// Vim starts with encoding=latin1 and garbles Chinese even though cat passes
// UTF-8 bytes through fine. Non-UTF-8 LC_ALL/LC_CTYPE/LANG values are removed
// so they cannot override a good value, and a terminal-valid UTF-8 locale is
// supplied when missing.
func NormalizeEnv(env []string, shell string) []string {
	lcAll, lcCtype, lang := "", "", ""
	for _, kv := range env {
		key, value, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		switch key {
		case "LC_ALL":
			lcAll = value
		case "LC_CTYPE":
			lcCtype = value
		case "LANG":
			lang = value
		}
	}
	out := make([]string, 0, len(env)+6)
	for _, kv := range env {
		key := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			key = kv[:i]
		}
		switch key {
		case "TERM", "COLORTERM", "TERM_PROGRAM", "SHELL":
			continue
		case "LC_ALL":
			if !isUTF8Locale(lcAll) {
				continue
			}
		case "LC_CTYPE":
			if !isUTF8Locale(lcCtype) {
				continue
			}
		case "LANG":
			if !isUTF8Locale(lang) {
				continue
			}
		}
		out = append(out, kv)
	}
	if !isUTF8Locale(lang) {
		out = append(out, "LANG="+localShellUTF8Lang())
	}
	if !isUTF8Locale(lcAll) && !isUTF8Locale(lcCtype) {
		out = append(out, "LC_CTYPE="+localShellUTF8CType())
	}
	out = append(out,
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		"TERM_PROGRAM=Fletra",
	)
	// SHELL is a Unix convention. Windows shells do not use it, and a
	// Windows path in SHELL can confuse MSYS/Git Bash tools.
	if runtime.GOOS != "windows" {
		out = append(out, "SHELL="+shell)
	}
	return out
}

func isUTF8Locale(value string) bool {
	value = strings.ToLower(value)
	return strings.Contains(value, "utf-8") || strings.Contains(value, "utf8")
}

func localShellUTF8CType() string {
	switch runtime.GOOS {
	case "darwin":
		return "UTF-8"
	case "windows":
		return "UTF-8"
	default:
		return "C.UTF-8"
	}
}

func localShellUTF8Lang() string {
	switch runtime.GOOS {
	case "darwin", "windows":
		return "en_US.UTF-8"
	default:
		return "C.UTF-8"
	}
}

func localShellFallbackPath() string {
	if runtime.GOOS == "windows" {
		root := strings.TrimSpace(os.Getenv("SystemRoot"))
		if root == "" {
			root = `C:\Windows`
		}
		return root + `\System32` + string(os.PathListSeparator) + root
	}
	return "/usr/bin:/bin"
}

func (s *LocalShell) pump() {
	defer func() {
		localShellReap(s)
		liveLocalShells.Delete(s)
		close(s.done)
	}()
	buf := make([]byte, 32*1024)
	for {
		n, err := s.pty.Read(buf)
		if n > 0 {
			data := make([]byte, n)
			copy(data, buf[:n])
			s.appendBacklog(data)
		}
		if err != nil {
			break
		}
	}

	var waitErr error
	select {
	case waitErr = <-s.waitCh:
	case <-time.After(2 * time.Second):
		// A shell that ignores its normal termination signal gets one more
		// forced kill, but never block the terminal tab forever waiting for
		// the process to be reaped.
		localShellTerminate(s)
		select {
		case waitErr = <-s.waitCh:
		case <-time.After(2 * time.Second):
			waitErr = errors.New(i18n.L("本地终端进程未能及时退出"))
		}
	}
	reason := i18n.L("本地终端已结束")
	if s.closing.Load() {
		reason = i18n.L("本地终端已关闭")
	} else if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			reason = i18n.L("本地终端已结束（退出码 %d）", exitErr.ExitCode())
		}
	}
	s.closed.Store(true)
	s.notifyClosed(reason)
}

func (s *LocalShell) appendBacklog(data []byte) {
	s.mu.Lock()
	s.backlog = append(s.backlog, data...)
	if len(s.backlog) > localBacklogLimit {
		excess := len(s.backlog) - localBacklogLimit
		s.backlog = append([]byte(nil), s.backlog[excess:]...)
	}
	output := s.output
	s.mu.Unlock()
	if output != nil {
		output(data)
	}
}

// AttachOutput installs the live-output callback and returns the backlog
// collected before it was attached. The callback runs on the PTY reader
// goroutine.
func (s *LocalShell) AttachOutput(fn func([]byte)) []byte {
	s.mu.Lock()
	s.output = fn
	backlog := append([]byte(nil), s.backlog...)
	s.mu.Unlock()
	return backlog
}

// SetClosed installs the callback that runs once when the shell exits.
func (s *LocalShell) SetClosed(fn func(string)) {
	s.mu.Lock()
	s.onClosed = fn
	s.mu.Unlock()
}

func (s *LocalShell) notifyClosed(reason string) {
	s.closeNote.Do(func() {
		s.mu.Lock()
		fn := s.onClosed
		s.mu.Unlock()
		if fn != nil {
			fn(reason)
		}
	})
}

func (s *LocalShell) Backlog() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.backlog...)
}

func (s *LocalShell) Closed() bool { return s.closed.Load() }

// ForegroundBusy reports whether the shell has a foreground job. Unix asks the
// terminal for its foreground process group. Windows has no process groups on
// the ConPTY side, so the platform hook checks the shell's child tree and
// ignores the console host processes that are always present.
func (s *LocalShell) ForegroundBusy() bool {
	if s == nil || s.closed.Load() || s.closing.Load() || s.pty == nil || s.pid <= 0 {
		return false
	}
	// Close can close the master between the state check and the ioctl.
	// Holding the read side of opMu makes the check and the platform query one
	// atomic operation with respect to Close; a failed query means idle.
	s.opMu.RLock()
	defer s.opMu.RUnlock()
	return localShellForegroundBusy(s)
}

func (s *LocalShell) Write(data []byte) error {
	s.opMu.RLock()
	defer s.opMu.RUnlock()
	if s.closed.Load() || s.closing.Load() {
		return errors.New(i18n.L("本地终端已关闭"))
	}
	_, err := s.pty.Write(data)
	return err
}

func (s *LocalShell) Resize(cols, rows int) error {
	s.opMu.RLock()
	defer s.opMu.RUnlock()
	if s.closed.Load() || s.closing.Load() {
		return errors.New(i18n.L("本地终端已关闭"))
	}
	if cols < 2 {
		cols = 80
	}
	if rows < 2 {
		rows = 24
	}
	return s.pty.Resize(cols, rows)
}

// Close ends the shell and its whole process tree. Unix sends SIGHUP to the
// session's process group and eventually SIGKILL; Windows terminates the Job
// Object, which covers PowerShell/cmd and every child they started.
func (s *LocalShell) Close() {
	s.closeOnce.Do(func() {
		s.closing.Store(true)
		s.closed.Store(true)
		pid := s.pid
		s.opMu.Lock()
		localShellTerminate(s)
		_ = s.pty.Close()
		s.opMu.Unlock()
		if pid > 0 {
			go func() {
				timer := time.NewTimer(300 * time.Millisecond)
				defer timer.Stop()
				<-timer.C
				// The shell itself usually exits on SIGHUP, but a background
				// job can ignore it. Always run the second pass: the Unix
				// implementation keeps the first process-tree snapshot so
				// those detached jobs still receive SIGKILL after the shell
				// has already been reaped. Windows reuses the Job Object.
				localShellForceKill(s)
			}()
		}
	})
}

// waitUntil gives the child process group a bounded chance to exit. The
// asynchronous kill fallback covers a shell that ignores termination; shutdown
// still calls this once so quitting the app does not leave an orphaned
// terminal behind.
func (s *LocalShell) waitUntil(deadline time.Time) {
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return
	}
	select {
	case <-s.done:
	case <-time.After(remaining):
	}
}

// WaitLocalShells reaps the process groups that closeLocalSession just
// signaled. It is only used on app shutdown, where a bounded delay is better
// than leaving a detached shell behind.
func WaitLocalShells(deadline time.Time) {
	liveLocalShells.Range(func(key, _ any) bool {
		if sh, ok := key.(*LocalShell); ok {
			sh.waitUntil(deadline)
		}
		return time.Now().Before(deadline)
	})
}

// ShellName is the short name shown in the local terminal header.
func (s *LocalShell) ShellName() string {
	if s.Path == "" {
		return "Shell"
	}
	name := filepath.Base(s.Path)
	if runtime.GOOS == "windows" {
		name = strings.TrimSuffix(name, filepath.Ext(name))
		switch strings.ToLower(name) {
		case "powershell":
			return "Windows PowerShell"
		case "pwsh":
			return "PowerShell 7"
		}
	}
	return name
}

func localShellDefaultWindows() string {
	if comspec := strings.TrimSpace(os.Getenv("COMSPEC")); comspec != "" {
		if info, err := os.Stat(comspec); err == nil && !info.IsDir() {
			return comspec
		}
	}
	if p, err := exec.LookPath("cmd.exe"); err == nil {
		return p
	}
	root := strings.TrimSpace(os.Getenv("SystemRoot"))
	if root == "" {
		root = `C:\Windows`
	}
	return root + `\System32\cmd.exe`
}
