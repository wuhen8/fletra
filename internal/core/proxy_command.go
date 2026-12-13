package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

// proxyCommandConn exposes a ProxyCommand process as a net.Conn. The process
// stdin/stdout are bridged through an in-memory pipe so SSH sees a normal
// stream with working deadlines; closing the connection kills the process.
type proxyCommandConn struct {
	sshConn    net.Conn
	procConn   net.Conn
	stdin      io.WriteCloser
	stdout     io.ReadCloser
	stderrPipe io.ReadCloser
	cmd        *exec.Cmd
	stderr     *proxyCommandStderr
	stderrDone chan struct{}
	done       chan struct{}
	waitMu     sync.Mutex
	waitErr    error
	target     string

	closeOnce   sync.Once
	closed      atomic.Bool
	startupDone atomic.Bool
}

func (h *Hub) dialProxyCommand(ctx context.Context, host HostConfig, loginUser, targetAddr string, timeout time.Duration) (net.Conn, error) {
	command, err := expandProxyCommand(host.ProxyCommand, host, loginUser)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	shell, shellArgs := proxyCommandShell()
	cmd := exec.Command(shell, append(shellArgs, command)...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, err
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, err
	}
	stderr := &proxyCommandStderr{}
	cmd.Env = os.Environ()
	configureProxyCommand(cmd)
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		_ = stderrPipe.Close()
		return nil, fmt.Errorf(L("启动代理命令失败：%w"), err)
	}
	sshConn, procConn := net.Pipe()
	if timeout > 0 {
		_ = sshConn.SetDeadline(time.Now().Add(timeout))
	}
	c := &proxyCommandConn{
		sshConn:    sshConn,
		procConn:   procConn,
		stdin:      stdin,
		stdout:     stdout,
		stderrPipe: stderrPipe,
		cmd:        cmd,
		stderr:     stderr,
		stderrDone: make(chan struct{}),
		done:       make(chan struct{}),
		target:     targetAddr,
	}
	go func() {
		_, _ = io.Copy(stdin, procConn)
		_ = stdin.Close()
	}()
	go func() {
		_, _ = io.Copy(procConn, stdout)
		_ = procConn.Close()
	}()
	go func() {
		_, _ = io.Copy(stderr, stderrPipe)
		_ = stderrPipe.Close()
		close(c.stderrDone)
	}()
	go c.wait()
	if err := ctx.Err(); err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

func proxyCommandShell() (string, []string) {
	if runtime.GOOS == "windows" {
		shell := os.Getenv("COMSPEC")
		if shell == "" {
			shell = "cmd.exe"
		}
		return shell, []string{"/D", "/S", "/C"}
	}
	return "/bin/sh", []string{"-c"}
}

// expandProxyCommand substitutes the tokens Motty and OpenSSH users expect.
// Substituted values are restricted to characters that cannot become shell
// syntax. This keeps a hostname such as "-oProxyCommand=..." from turning
// into an option and prevents command injection through a username.
func expandProxyCommand(template string, host HostConfig, loginUser string) (string, error) {
	template = strings.TrimSpace(template)
	if template == "" {
		return "", errors.New(L("代理命令为空"))
	}
	port := host.Port
	if port <= 0 {
		port = 22
	}
	hostName := strings.TrimSpace(host.Address)
	user := strings.TrimSpace(loginUser)
	var out strings.Builder
	for i := 0; i < len(template); i++ {
		if template[i] != '%' || i+1 >= len(template) {
			out.WriteByte(template[i])
			continue
		}
		token := template[i+1]
		switch token {
		case '%':
			out.WriteByte('%')
			i++
		case 'h':
			if !safeProxyToken(hostName) {
				return "", fmt.Errorf(L("主机地址包含代理命令不支持的特殊字符：%q"), hostName)
			}
			out.WriteString(hostName)
			i++
		case 'p':
			out.WriteString(fmt.Sprintf("%d", port))
			i++
		case 'r':
			if !safeProxyToken(user) {
				return "", fmt.Errorf(L("登录用户名包含代理命令不支持的特殊字符：%q"), user)
			}
			out.WriteString(user)
			i++
		default:
			// Preserve tokens outside the supported subset, matching
			// OpenSSH's behavior for unsupported % expansions.
			out.WriteByte('%')
		}
	}
	return out.String(), nil
}

func safeProxyToken(value string) bool {
	if value == "" || strings.HasPrefix(value, "-") {
		return false
	}
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			continue
		}
		switch r {
		case '.', '_', '-', ':', '@', '+':
			continue
		default:
			return false
		}
	}
	return true
}

func (c *proxyCommandConn) wait() {
	err := c.cmd.Wait()
	c.waitMu.Lock()
	c.waitErr = err
	c.waitMu.Unlock()
	close(c.done)
}

func (c *proxyCommandConn) Read(p []byte) (int, error) {
	n, err := c.sshConn.Read(p)
	if n > 0 && !c.startupDone.Swap(true) {
		// The proxy has relayed the SSH banner. The absolute startup deadline
		// must not cut off a host-key confirmation that starts here.
		_ = c.sshConn.SetDeadline(time.Time{})
	}
	if err != nil && !c.closed.Load() {
		wait := 200 * time.Millisecond
		if errors.Is(err, io.EOF) {
			// Give Wait a moment to publish the process status before
			// turning EOF into a more useful command error.
			wait = time.Second
		}
		select {
		case <-c.done:
			return n, c.commandError()
		case <-time.After(wait):
		}
	}
	if c.closed.Load() {
		return n, net.ErrClosed
	}
	return n, err
}

func (c *proxyCommandConn) Write(p []byte) (int, error) {
	if c.closed.Load() {
		return 0, net.ErrClosed
	}
	return c.sshConn.Write(p)
}

func (c *proxyCommandConn) commandError() error {
	select {
	case <-c.stderrDone:
	case <-time.After(200 * time.Millisecond):
	}
	msg := c.stderr.String()
	c.waitMu.Lock()
	waitErr := c.waitErr
	c.waitMu.Unlock()
	if waitErr == nil {
		if msg == "" {
			return errors.New(L("代理命令已退出"))
		}
		return fmt.Errorf(L("代理命令已退出：%s"), msg)
	}
	if msg == "" {
		return fmt.Errorf(L("代理命令已退出：%w"), waitErr)
	}
	return fmt.Errorf(L("代理命令已退出：%w：%s"), waitErr, msg)
}

func (c *proxyCommandConn) Close() error {
	var err error
	c.closeOnce.Do(func() {
		c.closed.Store(true)
		_ = c.sshConn.Close()
		_ = c.procConn.Close()
		_ = c.stdin.Close()
		_ = c.stdout.Close()
		_ = c.stderrPipe.Close()
		terminateProxyCommand(c.cmd)
		select {
		case <-c.done:
		case <-time.After(5 * time.Second):
			err = errors.New(L("等待代理命令退出超时"))
		}
	})
	return err
}

func (c *proxyCommandConn) LocalAddr() net.Addr {
	return proxyCommandAddr("local")
}

func (c *proxyCommandConn) RemoteAddr() net.Addr {
	return proxyCommandAddr(c.target)
}

func (c *proxyCommandConn) SetDeadline(t time.Time) error {
	return c.sshConn.SetDeadline(t)
}

func (c *proxyCommandConn) SetReadDeadline(t time.Time) error {
	return c.sshConn.SetReadDeadline(t)
}

func (c *proxyCommandConn) SetWriteDeadline(t time.Time) error {
	return c.sshConn.SetWriteDeadline(t)
}

type proxyCommandAddr string

func (a proxyCommandAddr) Network() string { return "proxy-command" }
func (a proxyCommandAddr) String() string  { return string(a) }

// proxyCommandStderr keeps the most recent output for connect errors. The
// buffer is bounded because a noisy proxy command must not grow the app's
// memory for as long as the connection lives.
type proxyCommandStderr struct {
	mu   sync.Mutex
	text []byte
}

func (w *proxyCommandStderr) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.text = append(w.text, p...)
	const limit = 4096
	if len(w.text) > limit {
		w.text = w.text[len(w.text)-limit:]
	}
	return len(p), nil
}

func (w *proxyCommandStderr) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	text := strings.TrimSpace(string(w.text))
	if text == "" {
		return ""
	}
	text = strings.Join(strings.Fields(text), " ")
	const limit = 600
	if len(text) > limit {
		text = text[:limit] + "…"
	}
	return text
}
