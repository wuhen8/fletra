//go:build !unix && !windows

package core

import "os/exec"

func configureProxyCommand(cmd *exec.Cmd) {}

func terminateProxyCommand(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
