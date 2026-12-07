//go:build linux || darwin

package main

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// TestLocalShellCloseKillsBackgroundTree verifies the second SIGKILL pass
// against a background job that ignores SIGHUP. The interactive shell exits on
// SIGHUP before the 300 ms force-kill timer, so this also covers retaining the
// first process-tree snapshot across the shell's own reap.
func TestLocalShellCloseKillsBackgroundTree(t *testing.T) {
	sh, err := startLocalShellWithArgs("/bin/sh", []string{"-i"}, 80, 24)
	if err != nil {
		t.Fatalf("start shell: %v", err)
	}
	defer sh.Close()

	var mu sync.Mutex
	var output bytes.Buffer
	sh.AttachOutput(func(data []byte) {
		mu.Lock()
		output.Write(data)
		mu.Unlock()
	})
	if err := sh.Write([]byte("sh -c 'trap \"\" HUP; sleep 30' >/dev/null 2>&1 & echo FLETRA_CHILD:$!\n")); err != nil {
		t.Fatalf("write command: %v", err)
	}

	var child int
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		text := output.String()
		mu.Unlock()
		if i := strings.LastIndex(text, "FLETRA_CHILD:"); i >= 0 {
			rest := text[i+len("FLETRA_CHILD:"):]
			field := strings.Fields(rest)
			if len(field) > 0 {
				child, _ = strconv.Atoi(field[0])
			}
			if child > 0 {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if child <= 0 {
		t.Fatalf("background child pid not reported; output=%q", output.String())
	}

	sh.Close()
	deadline = time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if !processTreeTestAlive(child) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("background child %d still alive after Close", child)
}

func processTreeTestAlive(pid int) bool {
	if err := syscall.Kill(pid, 0); err != nil {
		return false
	}
	// A zombie has already exited but is waiting to be reaped by init; it is
	// not a live background job.
	if data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat"); err == nil {
		text := string(data)
		if close := strings.LastIndexByte(text, ')'); close >= 0 && close+2 < len(text) {
			if text[close+2] == 'Z' {
				return false
			}
		}
	}
	return true
}
