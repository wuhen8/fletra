package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalSecretCommandExpandsDirectly(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	d := newTestDesk(t)
	defer d.app.Close()
	if err := d.app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	if err := d.app.SaveSecretVariable("TOKEN", "123456"); err != nil {
		t.Fatal(err)
	}
	ls := seedLocalSession(t, d)
	w := &recordingTermWriter{}
	ls.Term.shell = w

	d.sendCommandLine("echo {{secret.TOKEN}}", ls.ID)

	command := w.text()
	if command != "echo 123456\r" {
		t.Fatalf("terminal command = %q, want direct expansion", command)
	}
	if strings.Contains(command, ".fletra-") || strings.Contains(command, "nohup") || strings.Contains(command, ". '") {
		t.Fatalf("terminal command still stages a script: %q", command)
	}
	if d.commandText != "" {
		t.Fatalf("command input not cleared: %q", d.commandText)
	}
	if files, err := filepath.Glob(filepath.Join(temp, ".fletra-*")); err != nil || len(files) != 0 {
		t.Fatalf("staged files = %v, %v", files, err)
	}
	if masked := string(ls.Term.maskTerminalOutput([]byte("result 123456\n"))); masked != "result ***\n" {
		t.Fatalf("terminal output mask = %q", masked)
	}
	if redacted := ls.Term.redactTerminalText("copy 123456"); redacted != "copy ***" {
		t.Fatalf("terminal copy mask = %q", redacted)
	}
}

func TestTerminalOutputMaskerAcrossChunks(t *testing.T) {
	var m secretOutputMasker
	m.add("123", "long-secret")
	if got := string(m.filter([]byte("before 12"))); got != "before " {
		t.Fatalf("first chunk = %q", got)
	}
	if got := string(m.filter([]byte("3 after"))); got != "*** after" {
		t.Fatalf("second chunk = %q", got)
	}
	if got := m.redact("echo 123 / long-secret"); got != "echo *** / ***" {
		t.Fatalf("redact = %q", got)
	}
}

func TestSecretCommandToAllTargets(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	if err := d.app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	if err := d.app.SaveSecretVariable("TOKEN", "123456"); err != nil {
		t.Fatal(err)
	}
	d.ensureHostTab("a")
	d.ensureHostTab("b")
	w1, w2 := &recordingTermWriter{}, &recordingTermWriter{}
	d.termFor("a").shell = w1
	d.termFor("b").shell = w2
	d.commandTarget = "all"
	d.sendCommandLine("echo {{secret.TOKEN}}", "a")
	if w1.text() != "echo 123456\r" || w2.text() != "echo 123456\r" {
		t.Fatalf("secret all: a=%q b=%q", w1.text(), w2.text())
	}
	if masked := string(d.termFor("b").maskTerminalOutput([]byte("123456\n"))); masked != "***\n" {
		t.Fatalf("second target mask = %q", masked)
	}
}
