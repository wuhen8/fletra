package main

import (
	"strings"
	"testing"
	"time"

	gopty "github.com/aymanbagabas/go-pty"
)

func TestPtySmoke(t *testing.T) {
	term, err := gopty.New()
	if err != nil {
		t.Skipf("pty unavailable: %v", err)
	}
	defer term.Close()
	shell := ptyShellPath()
	cmd := term.Command(shell)
	cmd.Env = ptyEnv(shell)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start %q: %v", shell, err)
	}
	defer cmd.Process.Kill()
	if _, err := term.Write([]byte("printf 'fletra-pty-ok\\n'\n")); err != nil {
		t.Fatal(err)
	}
	out := make(chan string, 1)
	go func() {
		buf := make([]byte, 4096)
		var sb strings.Builder
		for {
			n, err := term.Read(buf)
			if n > 0 {
				sb.Write(buf[:n])
				if strings.Contains(sb.String(), "fletra-pty-ok") {
					out <- sb.String()
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	select {
	case got := <-out:
		if !strings.Contains(got, "fletra-pty-ok") {
			t.Fatalf("unexpected pty output: %q", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("pty shell did not respond")
	}
}

func TestPtyShellPath(t *testing.T) {
	path := ptyShellPath()
	if path == "" {
		t.Fatal("empty shell path")
	}
	if !strings.Contains(path, "sh") && !strings.Contains(path, "cmd") && !strings.Contains(path, "powershell") {
		t.Fatalf("unexpected shell path: %q", path)
	}
}
