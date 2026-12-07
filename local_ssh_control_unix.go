//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
)

func newLocalSSHControl() (*localSSHControl, error) {
	sshPath, err := exec.LookPath("ssh")
	if err != nil {
		return nil, err
	}
	// OpenSSH rejects a ControlPath of 104 bytes or more, and macOS puts
	// os.TempDir() under /var/folders/... with a long machine-specific prefix.
	// Control sockets live in a short private directory instead: /tmp plus
	// a random name and the 40-byte %C hash stay far below the limit.
	dir, err := os.MkdirTemp(controlTempRoot(), "fletra-ssh-")
	if err != nil {
		return nil, err
	}
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	script := "#!/bin/sh\n" +
		"exec \"$FLETRA_REAL_SSH\" -o ControlMaster=auto -o ControlPersist=no " +
		"-o \"ControlPath=$FLETRA_CONTROL_DIR/%C\" \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(script), 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	return &localSSHControl{Dir: dir, BinDir: bin, SSHPath: sshPath}, nil
}

// controlTempRoot prefers /tmp because the path is baked into ControlPath,
// where every byte counts. It falls back to the platform temp dir when /tmp
// is missing or not writable.
func controlTempRoot() string {
	if fi, err := os.Stat("/tmp"); err == nil && fi.IsDir() {
		return "/tmp"
	}
	return os.TempDir()
}
