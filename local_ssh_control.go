package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// localSSHControl lets the SFTP panel use the exact SSH connection that the
// user's own ssh command established. A tiny ssh wrapper in PATH adds
// ControlMaster/ControlPath; the SFTP bridge later opens the sftp subsystem
// through that control socket, so ssh does all authentication once.
//
// The type and its helpers are shared, but only Unix can create the wrapper.
// Win32-OpenSSH accepts ControlMaster options without implementing them, so
// Windows reports the limitation instead of silently failing.
type localSSHControl struct {
	Dir     string
	BinDir  string
	SSHPath string
}

func (c *localSSHControl) Env() []string {
	return []string{
		"FLETRA_REAL_SSH=" + c.SSHPath,
		"FLETRA_CONTROL_DIR=" + c.Dir,
		"FLETRA_WRAPPER_BIN=" + c.BinDir,
	}
}

func (c *localSSHControl) Cleanup() {
	if c != nil {
		_ = os.RemoveAll(c.Dir)
	}
}

// WaitSocket waits for OpenSSH to create the master socket for this session.
// One local terminal has one active ssh at a time, so the socket in its
// private directory is unambiguous.
func (c *localSSHControl) WaitSocket(ctx context.Context) (string, error) {
	if c == nil {
		return "", fmt.Errorf("no ssh control")
	}
	tick := time.NewTicker(150 * time.Millisecond)
	defer tick.Stop()
	for {
		entries, err := os.ReadDir(c.Dir)
		if err == nil {
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				info, err := e.Info()
				if err == nil && info.Mode()&os.ModeSocket != 0 {
					return filepath.Join(c.Dir, e.Name()), nil
				}
			}
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-tick.C:
		}
	}
}
