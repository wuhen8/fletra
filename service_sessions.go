package main

import (
	"context"
	"encoding/base64"
	"errors"
	"time"

	"github.com/wuhen8/fletra/internal/sshexec"
)

// Sessions is the service for connections and interactive terminals.
type Sessions struct {
	app *App
}

// Connect logs in to a host and returns the outcome.
func (s *Sessions) Connect(ctx context.Context, hostID string) ConnectResult {
	return s.app.hub.Connect(ctx, hostID)
}

// Disconnect closes a host's connection and terminals.
func (s *Sessions) Disconnect(hostID string) {
	s.app.hub.Disconnect(hostID)
}

// Status reports whether a host is connected.
func (s *Sessions) Status(hostID string) ConnectionStatus {
	return s.app.hub.Status(hostID)
}

// OpenShell opens an interactive terminal and returns its ID.
func (s *Sessions) OpenShell(ctx context.Context, hostID string, cols, rows int) (ShellInfo, error) {
	return s.app.hub.OpenShell(ctx, hostID, cols, rows)
}

// WriteShell sends input to a terminal, base64 encoded.
func (s *Sessions) WriteShell(shellID, data string) error {
	sh, err := s.app.hub.Shell(shellID)
	if err != nil {
		return err
	}
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return err
	}
	return sh.Write(raw)
}

// ResizeShell tells a terminal's remote PTY its new size.
func (s *Sessions) ResizeShell(shellID string, cols, rows int) error {
	sh, err := s.app.hub.Shell(shellID)
	if err != nil {
		return err
	}
	return sh.Resize(cols, rows)
}

// CloseShell ends a terminal.
func (s *Sessions) CloseShell(shellID string) {
	if sh, err := s.app.hub.Shell(shellID); err == nil {
		sh.Close()
	}
}

// Backlog returns a terminal's recent output, base64 encoded, to repaint a
// reopened view.
func (s *Sessions) Backlog(shellID string) (string, error) {
	sh, err := s.app.hub.Shell(shellID)
	if err != nil {
		return "", err
	}
	return sh.Backlog(), nil
}

// RunCommand runs one command on one host and returns its output.
func (s *Sessions) RunCommand(ctx context.Context, hostID, command string) (CommandResult, error) {
	if command == "" {
		return CommandResult{}, errors.New(L("请输入要执行的命令"))
	}
	conn, err := s.app.hub.Ensure(ctx, hostID)
	if err != nil {
		return CommandResult{}, err
	}
	conn.mu.Lock()
	client := conn.client
	conn.mu.Unlock()
	if client == nil {
		return CommandResult{}, errors.New(L("未连接"))
	}
	var out []byte
	start := time.Now()
	code, err := sshexec.Run(ctx, client, command, func(kind string, data []byte) {
		if kind == "stdout" || kind == "stderr" {
			out = append(out, data...)
		}
	}, start)
	res := CommandResult{Output: string(out), ExitCode: code}
	if err != nil {
		res.Error = err.Error()
	}
	return res, err
}
