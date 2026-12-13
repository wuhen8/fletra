//go:build unix

package core

import (
	"os/exec"
	"syscall"
)

// configureProxyCommand puts the shell and everything it starts in a fresh
// process group. Closing the SSH transport can then terminate the whole
// local proxy tree instead of leaving helper processes behind.
func configureProxyCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func terminateProxyCommand(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	// The shell is the process-group leader (Setpgid). A negative pid sends
	// the signal to every process in that group.
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	_ = cmd.Process.Kill()
}
