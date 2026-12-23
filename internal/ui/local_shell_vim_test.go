package ui

import (
	"bytes"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wuhen8/fletra/internal/localshell"
)

func TestLocalShellVimEncoding(t *testing.T) {
	if _, err := exec.LookPath("vim"); err != nil {
		t.Skip("vim not installed")
	}
	sh, err := localshell.StartLocalShellSpec(localshell.Choice{Path: "/bin/sh", Args: []string{"-i"}}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer sh.Close()
	var mu sync.Mutex
	var out bytes.Buffer
	backlog := sh.AttachOutput(func(data []byte) {
		mu.Lock()
		out.Write(data)
		mu.Unlock()
	})
	mu.Lock()
	out.Write(backlog)
	mu.Unlock()
	if err := sh.Write([]byte("vim -u NONE -es +'set encoding?' +q\n")); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		got := out.String()
		mu.Unlock()
		if strings.Contains(got, "encoding=utf-8") {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	got := out.String()
	mu.Unlock()
	t.Fatalf("vim encoding not utf-8: %q", got)
}
