//go:build windows

package core

import "os/exec"

// Windows has no process groups in the Unix sense. The shell is terminated
// here; descendants that detach themselves are outside this handle.
func configureProxyCommand(cmd *exec.Cmd) {}

func terminateProxyCommand(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
