package main

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestTerminalTitleTracksOSC0And2(t *testing.T) {
	ts, _ := newScrollTestTerm(t)
	ts.feed([]byte("\x1b]0;vim README.md\x07"))
	if ts.title != "vim README.md" {
		t.Fatalf("OSC 0 title = %q", ts.title)
	}
	ts.feed([]byte("\x1b]2;~/src/fletra\x1b\\"))
	if ts.title != "~/src/fletra" {
		t.Fatalf("OSC 2 title = %q", ts.title)
	}
}

func TestTerminalOSC52WritesClipboardOnly(t *testing.T) {
	ts, _ := newScrollTestTerm(t)
	var got string
	ts.onClipboard = func(s string) { got = s }
	data := base64.StdEncoding.EncodeToString([]byte("copied"))
	ts.feed([]byte("\x1b]52;c;" + data + "\x07"))
	if got != "copied" {
		t.Fatalf("clipboard = %q", got)
	}
	// A read request must never reach the callback.
	got = ""
	ts.feed([]byte("\x1b]52;c;?\x07"))
	if got != "" {
		t.Fatalf("clipboard read request returned %q", got)
	}
}

func TestTerminalOSC7ReportsCwd(t *testing.T) {
	ts, _ := newScrollTestTerm(t)
	var got string
	ts.onCwd = func(p string) { got = p }
	ts.feed([]byte("\x1b]7;file://host/home/me/project\x07"))
	if got != "/home/me/project" {
		t.Fatalf("cwd = %q", got)
	}
	if ts.cwd != "/home/me/project" {
		t.Fatalf("stored cwd = %q", ts.cwd)
	}
}

func TestTerminalOSC9NotificationAndProgress(t *testing.T) {
	ts, _ := newScrollTestTerm(t)
	var msg string
	ts.onNotify = func(s string) { msg = s }
	ts.feed([]byte("\x1b]9;build finished\x07"))
	if msg != "build finished" {
		t.Fatalf("notification = %q", msg)
	}
	ts.feed([]byte("\x1b]9;4;1;42\x07"))
	if ts.progressState != 1 || ts.progressPct != 42 {
		t.Fatalf("progress = %d/%d", ts.progressState, ts.progressPct)
	}
}

func TestTerminalPromptJumpUsesOSC133(t *testing.T) {
	ts, _ := newScrollTestTerm(t)
	ts.emu.Resize(20, 4)
	for i := 0; i < 4; i++ {
		ts.feed([]byte("filler\r\n"))
	}
	ts.feed([]byte("\x1b]133;A\x07"))
	ts.feed([]byte("$ make\r\n"))
	for i := 0; i < 8; i++ {
		ts.feed([]byte("more\r\n"))
	}
	if len(ts.prompts) == 0 {
		t.Fatal("OSC 133 A did not record a prompt")
	}
	if !ts.jumpPrompt(-1) {
		t.Fatal("jumpPrompt did not find the mark")
	}
	if ts.scroll == 0 {
		t.Fatal("jumpPrompt did not scroll")
	}
}

func TestSynchronizedOutputIsHeldUntilReset(t *testing.T) {
	ts, _ := newScrollTestTerm(t)
	ts.emu.Resize(20, 4)
	ts.feed([]byte("\x1b[?2026hhello"))
	if ts.syncBuf == nil {
		t.Fatal("2026h did not start buffering")
	}
	text, _ := termLineParts(ts, 0)
	if strings.Contains(text, "hello") {
		t.Fatalf("partial frame reached the screen: %q", text)
	}
	ts.feed([]byte(" world\x1b[?2026l"))
	if ts.syncBuf != nil {
		t.Fatal("2026l did not release the buffer")
	}
	text, _ = termLineParts(ts, 0)
	if !strings.Contains(text, "hello world") {
		t.Fatalf("released frame = %q", text)
	}
}

func TestTerminalOSC777Notification(t *testing.T) {
	ts, _ := newScrollTestTerm(t)
	var msg string
	ts.onNotify = func(s string) { msg = s }
	ts.feed([]byte("\x1b]777;notify;Deploy;finished\x07"))
	if msg != "Deploy：finished" {
		t.Fatalf("777 notification = %q", msg)
	}
}

func TestTerminalOSC99ChunkedNotification(t *testing.T) {
	ts, _ := newScrollTestTerm(t)
	var msg string
	ts.onNotify = func(s string) { msg = s }
	ts.feed([]byte("\x1b]99;i=1:d=0:p=title;Build\x07"))
	ts.feed([]byte("\x1b]99;i=1:d=0:p=body;step \x07"))
	ts.feed([]byte("\x1b]99;i=1:p=body;done\x07"))
	if msg != "Build：step done" {
		t.Fatalf("99 notification = %q", msg)
	}
}
