package ui

import (
	"bytes"
	"errors"
	"sync"
	"testing"
	"time"
)

// blockingWriter parks every Write until release is closed, mimicking an SSH
// channel whose window the peer stopped draining.
type blockingWriter struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once

	mu   sync.Mutex
	got  bytes.Buffer
	fail error
}

func newBlockingWriter() *blockingWriter {
	return &blockingWriter{started: make(chan struct{}), release: make(chan struct{})}
}

func (w *blockingWriter) Write(b []byte) error {
	w.once.Do(func() { close(w.started) })
	<-w.release
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.fail != nil {
		return w.fail
	}
	w.got.Write(b)
	return nil
}

func (w *blockingWriter) Resize(int, int) error { return nil }

func (w *blockingWriter) data() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.got.String()
}

func TestTerminalInputQueueDoesNotBlockCaller(t *testing.T) {
	w := newBlockingWriter()
	q := &terminalInputQueue{}
	q.bind(func() termWriter { return w }, nil)

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 3; i++ {
			if err := q.push([]byte{'a' + byte(i)}); err != nil {
				t.Errorf("push %d: %v", i, err)
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("push blocked on a stuck writer")
	}
	select {
	case <-w.started:
	case <-time.After(2 * time.Second):
		t.Fatal("writer never started")
	}
	close(w.release)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && w.data() != "abc" {
		time.Sleep(10 * time.Millisecond)
	}
	if got := w.data(); got != "abc" {
		t.Fatalf("wrote %q, want %q", got, "abc")
	}
}

func TestTerminalInputQueueReportsBacklogOnce(t *testing.T) {
	w := newBlockingWriter()
	q := &terminalInputQueue{}
	q.bind(func() termWriter { return w }, nil)

	chunk := make([]byte, 64<<10)
	errs := 0
	for i := 0; i < 40; i++ {
		if err := q.push(chunk); err != nil {
			errs++
		}
	}
	if errs != 1 {
		t.Fatalf("backlog reported %d times, want 1", errs)
	}
	close(w.release)
}

func TestTerminalInputQueueResetDropsQueuedBytes(t *testing.T) {
	w := newBlockingWriter()
	q := &terminalInputQueue{}
	q.bind(func() termWriter { return w }, nil)
	if err := q.push([]byte("old")); err != nil {
		t.Fatalf("push: %v", err)
	}
	select {
	case <-w.started:
	case <-time.After(2 * time.Second):
		t.Fatal("writer never started")
	}
	if err := q.push([]byte("new")); err != nil {
		t.Fatalf("push: %v", err)
	}
	q.reset()
	close(w.release)
	time.Sleep(150 * time.Millisecond)
	if got := w.data(); got != "old" {
		t.Fatalf("wrote %q, want only the in-flight chunk", got)
	}
}

func TestTerminalInputQueueReportsWriteError(t *testing.T) {
	w := &blockingWriter{started: make(chan struct{}), release: make(chan struct{})}
	w.fail = errors.New("broken pipe")
	close(w.release)
	q := &terminalInputQueue{}
	gotErr := make(chan error, 1)
	q.bind(func() termWriter { return w }, func(err error) { gotErr <- err })
	if err := q.push([]byte("x")); err != nil {
		t.Fatalf("push: %v", err)
	}
	select {
	case err := <-gotErr:
		if err == nil || err.Error() != "broken pipe" {
			t.Fatalf("error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("write error not reported")
	}
}
func TestTermStateCloseIsIdempotent(t *testing.T) {
	ts := newTermState()
	ts.close()
	ts.close()
	if err := ts.pushInput([]byte("x")); err != nil {
		t.Fatalf("push after close: %v", err)
	}
	if _, err := ts.emu.Read(make([]byte, 8)); err == nil {
		t.Fatal("emulator still open after terminal close")
	}
}

// TestTerminalInputQueueReportsAgainAfterDrain: once the jam clears the next
// one must warn again, otherwise the user never hears about a second stall.
func TestTerminalInputQueueReportsAgainAfterDrain(t *testing.T) {
	first := newBlockingWriter()
	q := &terminalInputQueue{}
	q.bind(func() termWriter { return first }, nil)

	chunk := make([]byte, 64<<10)
	errs := 0
	for i := 0; i < 40; i++ {
		if err := q.push(chunk); err != nil {
			errs++
		}
	}
	if errs != 1 {
		t.Fatalf("first jam reported %d times, want 1", errs)
	}

	close(first.release)
	deadline := time.Now().Add(3 * time.Second)
	for {
		q.mu.Lock()
		drained := q.bytes == 0 && len(q.ch) == 0 && !q.reported
		q.mu.Unlock()
		if drained {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("queue never drained after the writer was released")
		}
		time.Sleep(5 * time.Millisecond)
	}

	second := newBlockingWriter()
	q.bind(func() termWriter { return second }, nil)
	errs = 0
	for i := 0; i < 40; i++ {
		if err := q.push(chunk); err != nil {
			errs++
		}
	}
	if errs != 1 {
		t.Fatalf("second jam reported %d times, want 1", errs)
	}
	close(second.release)
}

// TestTerminalInputQueueStaleInputStaysOnDeadWriter: bytes queued for a shell
// that then dies must stay on that writer, never reach the next shell bound to
// the tab, and the failure must be reported once.
func TestTerminalInputQueueStaleInputStaysOnDeadWriter(t *testing.T) {
	dead := &blockingWriter{started: make(chan struct{}), release: make(chan struct{})}
	dead.fail = errors.New("broken pipe")
	close(dead.release)
	gotErr := make(chan error, 1)
	q := &terminalInputQueue{}
	q.bind(func() termWriter { return dead }, func(err error) { gotErr <- err })
	for i := 0; i < 8; i++ {
		if err := q.push([]byte("stale")); err != nil {
			t.Fatalf("push %d: %v", i, err)
		}
	}
	select {
	case <-gotErr:
	case <-time.After(2 * time.Second):
		t.Fatal("write error not reported")
	}
	// The writer keeps draining what is left (each write fails fast); wait for
	// the queue to settle instead of reading the counter mid-flight.
	deadline := time.Now().Add(2 * time.Second)
	for {
		q.mu.Lock()
		left := q.bytes
		q.mu.Unlock()
		if left == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("queued bytes kept after write error: %d", left)
		}
		time.Sleep(5 * time.Millisecond)
	}

	live := newBlockingWriter()
	q.bind(func() termWriter { return live }, nil)
	time.Sleep(100 * time.Millisecond)
	if got := live.data(); got != "" {
		t.Fatalf("stale input reached the next shell: %q", got)
	}
	close(live.release)
}

// TestTerminalInputQueueSyncWritePreservesOrder: a code block step waits for
// its own write, so bytes typed just before it cannot land after it.
func TestTerminalInputQueueSyncWritePreservesOrder(t *testing.T) {
	w := newBlockingWriter()
	q := &terminalInputQueue{}
	q.bind(func() termWriter { return w }, nil)

	if err := q.push([]byte("a")); err != nil {
		t.Fatalf("push: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- q.pushToSync(nil, []byte("b")) }()
	select {
	case err := <-done:
		t.Fatalf("sync write returned before the writer drained: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(w.release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("sync write: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("sync write never returned")
	}
	if got := w.data(); got != "ab" {
		t.Fatalf("wrote %q, want %q", got, "ab")
	}
}

// TestTerminalInputQueueSyncWriteReportsWriterError: the block runner has to
// see a dead channel instead of reporting success.
func TestTerminalInputQueueSyncWriteReportsWriterError(t *testing.T) {
	w := &blockingWriter{started: make(chan struct{}), release: make(chan struct{})}
	w.fail = errors.New("broken pipe")
	close(w.release)
	q := &terminalInputQueue{}
	q.bind(func() termWriter { return w }, nil)
	if err := q.pushToSync(nil, []byte("x")); err == nil {
		t.Fatal("sync write hid a writer error")
	}
}

// TestTerminalInputQueueSyncWriteReportsBacklog: a dropped chunk must fail the
// step, not pretend the command was sent.
func TestTerminalInputQueueSyncWriteReportsBacklog(t *testing.T) {
	w := newBlockingWriter()
	q := &terminalInputQueue{}
	q.bind(func() termWriter { return w }, nil)
	chunk := make([]byte, 64<<10)
	for i := 0; i < 40; i++ {
		_ = q.push(chunk)
	}
	if err := q.pushToSync(nil, []byte("late")); err == nil {
		t.Fatal("sync write accepted bytes into a jammed queue")
	}
	close(w.release)
}
