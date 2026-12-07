package main

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strconv"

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
	target := host.Address
	if host.Username != "" {
		target = host.Username + "@" + target
	}
	args := []string{"-S", socket, "-T", "-o", "ControlMaster=no", "-o", "ControlPath=" + socket}
	if host.Port != 0 && host.Port != 22 {
		args = append(args, "-p", strconv.Itoa(host.Port))
	}
	args = append(args, "-s", target, "sftp")

	runCtx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(runCtx, sshPath, args...)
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
		msg := string(c.stderr.Bytes())
		if msg != "" {
			return nil, fmt.Errorf(L("打开 SFTP 失败：%s"), msg)
		}
		return nil, fmt.Errorf(L("打开 SFTP 失败：%w"), err)
	}
	c.client = client
	h.mu.Lock()
	if old := h.controls[hostID]; old != nil {
		h.mu.Unlock()
		closeControl(old)
		h.mu.Lock()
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
