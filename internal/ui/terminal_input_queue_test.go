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
