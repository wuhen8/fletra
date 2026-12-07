package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecoverCrashWritesLogAndKeepsRunning(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.crashLogPath = filepath.Join(t.TempDir(), "logs", "crash.log")
	func() {
		defer d.recoverCrash("test.view")
		panic("boom")
	}()
	b, err := os.ReadFile(d.crashLogPath)
	if err != nil {
		t.Fatal(err)
	}
	log := string(b)
	for _, want := range []string{"where: test.view", "panic: boom", "goroutine"} {
		if !strings.Contains(log, want) {
			t.Fatalf("crash log missing %q:\n%s", want, log)
		}
	}
	if !d.noticeErr || d.notice == "" {
		t.Fatalf("recovery did not surface a notice: %+v", d.notice)
	}
}
