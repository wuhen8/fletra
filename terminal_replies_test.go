package main

import (
	"bytes"
	"sync"
	"testing"
	"time"
)

type replyRecorder struct {
	mu   sync.Mutex
	data bytes.Buffer
}

func (r *replyRecorder) Write(p []byte) error {
	r.mu.Lock()
	r.data.Write(p)
	r.mu.Unlock()
	return nil
}

func (r *replyRecorder) Resize(int, int) error { return nil }

func (r *replyRecorder) text() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.data.String()
}

func writeWithTimeout(t *testing.T, ts *termState, data string) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		_, _ = ts.emu.Write([]byte(data))
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("terminal query blocked: emulator reply pipe has no reader")
	}
}

func waitForReply(t *testing.T, r *replyRecorder) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if r.text() != "" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("terminal query received no reply")
}

func TestTerminalAnswersQueriesBeforeShell(t *testing.T) {
	ts := newTermState()
	w := &replyRecorder{}
	// A prompt can ask the terminal for its cursor position while the SSH
	// session is still being attached. The query must not block the UI.
	writeWithTimeout(t, ts, "\x1b[6n")
	ts.setShell(w)
	waitForReply(t, w)
	ts.clearShell()
}

func TestTerminalAnswersQueriesAfterReset(t *testing.T) {
	ts := newTermState()
	w := &replyRecorder{}
	ts.setShell(w)
	ts.startReplies()
	emu := ts.emu
	ts.reset()
	if ts.emu != emu {
		t.Fatal("reset replaced the emulator; the old reply pump still owns the pipe")
	}
	ts.setShell(w)
	ts.startReplies()

	writeWithTimeout(t, ts, "\x1b[6n")
	waitForReply(t, w)
	ts.clearShell()
}

func TestTerminalAnswersQueriesAfterClear(t *testing.T) {
	ts := newTermState()
	w := &replyRecorder{}
	ts.setShell(w)
	ts.startReplies()

	(&desk{}).clearTerminal(ts)
	ts.setShell(w)
	ts.startReplies()

	writeWithTimeout(t, ts, "\x1b[6n")
	waitForReply(t, w)
	ts.clearShell()
}
