//go:build !windows

package localshell

import (
	"sync"
	"syscall"

	gopty "github.com/aymanbagabas/go-pty"
	"golang.org/x/sys/unix"
)

// Process entries are captured before the shell exits. A force-kill happens
// 300 ms later, after the parent may already be gone, so retaining the first
// snapshot is what catches a background job that ignored SIGHUP.
type unixProcessEntry struct {
	pid    int
	ppid   int
	pgid   int
	zombie bool
}

var unixKillTargets sync.Map // map[*LocalShell][]unixProcessEntry

func localShellAfterStart(*LocalShell) error { return nil }

func localShellForegroundBusy(s *LocalShell) bool {
	u, ok := s.pty.(gopty.UnixPty)
	if !ok {
		return false
	}
	var pgrp int
	var ioctlErr error
	_ = u.Control(func(fd uintptr) {
		pgrp, ioctlErr = unix.IoctlGetInt(int(fd), unix.TIOCGPGRP)
	})
	if ioctlErr != nil {
		return false
	}
	return pgrp > 0 && pgrp != s.pid
}

func localShellTerminate(s *LocalShell) {
	if s.pid <= 0 {
		return
	}
	targets := unixRelatedProcesses(s.pid, unixProcessSnapshot())
	if len(targets) == 0 {
		// The shell may have exited between starting the close and reading the
		// table. Fall back to its process group so the original close behavior
		// still applies.
		_ = unix.Kill(-s.pid, syscall.SIGHUP)
		return
	}
	unixKillTargets.Store(s, targets)
	signalUnixProcesses(targets, syscall.SIGHUP)
}

func localShellForceKill(s *LocalShell) {
	if s.pid <= 0 {
		return
	}
	first, _ := unixKillTargets.Load(s)
	initial, _ := first.([]unixProcessEntry)
	unixKillTargets.Delete(s)
	targets := append(initial, unixRelatedProcesses(s.pid, unixProcessSnapshot())...)
	if len(targets) == 0 {
		_ = unix.Kill(-s.pid, syscall.SIGKILL)
		return
	}
	signalUnixProcesses(targets, syscall.SIGKILL)
}

func localShellReap(s *LocalShell) {
	// Keep the process-tree snapshot while a close is in progress: the shell
	// can be reaped on SIGHUP before the 300 ms SIGKILL pass runs, and the
	// snapshot is what keeps a detached background job from escaping.
	if !s.closing.Load() {
		unixKillTargets.Delete(s)
	}
}

// unixRelatedProcesses walks the parent-child tree rooted at rootPID. A
// terminal owns the whole subtree, not just the shell's foreground process
// group: a background pipeline gets its own process group, and a setsid child
// would otherwise escape a simple kill(-pid).
func unixRelatedProcesses(rootPID int, entries []unixProcessEntry) []unixProcessEntry {
	children := make(map[int][]unixProcessEntry, len(entries))
	byPID := make(map[int]unixProcessEntry, len(entries))
	for _, entry := range entries {
		if entry.pid <= 0 {
			continue
		}
		byPID[entry.pid] = entry
		children[entry.ppid] = append(children[entry.ppid], entry)
	}
	seen := make(map[int]bool, len(entries))
	queue := []int{rootPID}
	out := make([]unixProcessEntry, 0, 16)
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		if pid <= 0 || seen[pid] {
			continue
		}
		seen[pid] = true
		if entry, ok := byPID[pid]; ok {
			out = append(out, entry)
		}
		for _, child := range children[pid] {
			queue = append(queue, child.pid)
		}
	}
	return out
}

func signalUnixProcesses(entries []unixProcessEntry, signal syscall.Signal) {
	ownPID := unix.Getpid()
	ownPGID := unix.Getpgrp()
	groups := make(map[int]bool, len(entries))
	for _, entry := range entries {
		if entry.pid <= 0 || entry.zombie {
			continue
		}
		if entry.pgid > 0 && entry.pgid != ownPGID && !groups[entry.pgid] {
			groups[entry.pgid] = true
			if unix.Kill(-entry.pgid, signal) == nil {
				continue
			}
		}
		if entry.pid != ownPID {
			_ = unix.Kill(entry.pid, signal)
		}
	}
}
