package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/sftp"
)

// controlConn is an sftp subsystem opened through the OpenSSH control
// socket that the user's own ssh command created. It never authenticates:
// the master connection already did that.
type controlConn struct {
	client *sftp.Client
	cmd    *exec.Cmd
	cancel context.CancelFunc
	stderr bytes.Buffer
}

// localSSHTarget builds the user@host argument for the system ssh helper.
// OpenSSH accepts IPv6 literals only in brackets, so a bare `::1` would be
// parsed as host `:` and port `:1`. Usernames cannot contain `@` or shell
// separators because that would change which side is the host.
func localSSHTarget(host HostConfig) (string, error) {
	address := strings.TrimSpace(host.Address)
	if strings.HasPrefix(address, "[") && strings.HasSuffix(address, "]") {
		address = strings.TrimSpace(address[1 : len(address)-1])
	}
	if strings.Contains(address, ":") {
		ip, err := netip.ParseAddr(address)
		if err != nil || !ip.Is6() {
			return "", errors.New(L("主机地址包含非法字符"))
		}
	}
	if ip, err := netip.ParseAddr(address); err == nil && ip.Is6() {
		address = "[" + address + "]"
	}
	user := strings.TrimSpace(host.Username)
	if strings.HasPrefix(user, "-") || strings.ContainsAny(user, "@ \t\r\n\x00") {
		return "", errors.New(L("用户名包含非法字符"))
	}
	if address == "" || strings.HasPrefix(address, "-") || strings.ContainsAny(address, " \t\r\n\x00@") {
		return "", errors.New(L("主机地址包含非法字符"))
	}
	if user != "" {
		return user + "@" + address, nil
	}
	return address, nil
}

// tempCommandArgs builds the system ssh invocation that reuses the local
// terminal's control socket for a one-off command. The remote shell receives
// the whole command as one argument, so multiline scripts stay intact.
func tempCommandArgs(socket string, host HostConfig, command string) ([]string, error) {
	target, err := localSSHTarget(host)
	if err != nil {
		return nil, err
	}
	args := []string{"-S", socket, "-T", "-o", "ControlMaster=no", "-o", "ControlPath=" + socket}
	if host.Port != 0 && host.Port != 22 {
		args = append(args, "-p", strconv.Itoa(host.Port))
	}
	args = append(args, target, command)
	return args, nil
}

// RunTempCommand runs a shell command through the OpenSSH control socket
// created by the user's own local ssh command. It never authenticates again:
// the master connection already did, so temporary targets can provide host
// overview without saved passwords, keys or a default credential.
func (h *Hub) RunTempCommand(ctx context.Context, hostID, command string) (string, error) {
	if h.store == nil || !h.store.IsTempHost(hostID) {
		return "", errors.New(L("不是临时 SSH 目标"))
	}
	socket := h.store.TempControl(hostID)
	if socket == "" {
		return "", errors.New(L("等待临时 SSH 建立连接…"))
	}
	host, err := h.store.Host(hostID)
	if err != nil {
		return "", err
	}
	sshPath, err := exec.LookPath("ssh")
	if err != nil {
		return "", fmt.Errorf(L("找不到系统 ssh：%w"), err)
	}
	args, err := tempCommandArgs(socket, host, command)
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, sshPath, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx != nil && ctx.Err() == context.DeadlineExceeded {
			return "", errors.New(L("读取主机概况超时"))
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return "", errors.New(msg)
		}
		return "", fmt.Errorf(L("命令执行失败：%w"), err)
	}
	return stdout.String(), nil
}

func (h *Hub) controlClient(ctx context.Context, hostID, socket string) (*sftp.Client, error) {
	h.mu.Lock()
	if c := h.controls[hostID]; c != nil && c.client != nil {
		client := c.client
		h.mu.Unlock()
		return client, nil
	}
	h.mu.Unlock()

	host, err := h.store.Host(hostID)
	if err != nil {
		return nil, err
	}
	sshPath, err := exec.LookPath("ssh")
	if err != nil {
		return nil, fmt.Errorf(L("找不到系统 ssh：%w"), err)
	}
	target, err := localSSHTarget(host)
	if err != nil {
		return nil, err
	}
	args := []string{"-S", socket, "-T", "-o", "ControlMaster=no", "-o", "ControlPath=" + socket}
	if host.Port != 0 && host.Port != 22 {
		args = append(args, "-p", strconv.Itoa(host.Port))
	}
	args = append(args, "-s", target, "sftp")

	runCtx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(runCtx, sshPath, args...)
	// NewClientPipe performs the SFTP handshake on the pipes. A server that
	// accepts TCP but never speaks would block this call forever; kill the
	// helper if the handshake takes too long.
	startupTimer := time.AfterFunc(20*time.Second, func() {
		cancel()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	})
	defer startupTimer.Stop()
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	c := &controlConn{cmd: cmd, cancel: cancel}
	cmd.Stderr = &c.stderr
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf(L("打开 SFTP 失败：%w"), err)
	}
	client, err := sftp.NewClientPipe(stdout, stdin)
	if err != nil {
		cancel()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		msg := c.stderr.String()
		if msg != "" {
			return nil, fmt.Errorf(L("打开 SFTP 失败：%s"), msg)
		}
		return nil, fmt.Errorf(L("打开 SFTP 失败：%w"), err)
	}
	c.client = client
	h.mu.Lock()
	if old := h.controls[hostID]; old != nil && old.client != nil {
		// Another caller won the race while this helper was handshaking.
		// Keep the established one and discard the duplicate instead of
		// closing a client that the other caller is already using.
		existing := old.client
		h.mu.Unlock()
		closeControl(c)
		return existing, nil
	}
	h.controls[hostID] = c
	h.mu.Unlock()
	go func() {
		_ = cmd.Wait()
		h.mu.Lock()
		if h.controls[hostID] == c {
			delete(h.controls, hostID)
		}
		h.mu.Unlock()
	}()
	// The helper process can stay alive while the SFTP subsystem itself
	// reports EOF. Wait clears the cache on that event too, so the next file
	// operation does not receive a permanently dead cached client.
	go func() {
		_ = client.Wait()
		h.mu.Lock()
		if h.controls[hostID] == c && c.client == client {
			c.client = nil
			delete(h.controls, hostID)
		}
		h.mu.Unlock()
		_ = client.Close()
	}()
	return client, nil
}

func closeControl(c *controlConn) {
	if c == nil {
		return
	}
	if c.client != nil {
		_ = c.client.Close()
	}
	if c.cancel != nil {
		c.cancel()
	}
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
	}
}

func (h *Hub) closeControl(hostID string) {
	h.mu.Lock()
	c := h.controls[hostID]
	delete(h.controls, hostID)
	h.mu.Unlock()
	closeControl(c)
}
