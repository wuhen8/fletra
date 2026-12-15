package core

import (
	"encoding/base64"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
)

// safeTerminalCallback runs a UI callback from a terminal reader goroutine.
// A panic in the callback would otherwise take down the goroutine that owns
// the output pipe: the tab would stop updating and never report that it
// closed. Report the panic and keep the session alive instead.
func safeTerminalCallback(fn func()) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "fletra: terminal callback panic: %v\n", r)
		}
	}()
	fn()
}

const streamBacklogLimit = 256 << 10

// terminalBuffer holds recent output and the UI callbacks for the raw Telnet
// and serial sessions. It mirrors the SSH/local shell behaviour but keeps the
// new protocol code free of a second ad-hoc copy of that logic.
type terminalBuffer struct {
	mu       sync.Mutex
	backlog  []byte
	output   func([]byte)
	onClosed func(string)
	closed   atomic.Bool
	note     sync.Once
}

func (b *terminalBuffer) emit(id string, data []byte) {
	if len(data) == 0 {
		return
	}
	b.mu.Lock()
	b.backlog = append(b.backlog, data...)
	if len(b.backlog) > streamBacklogLimit {
		excess := len(b.backlog) - streamBacklogLimit
		b.backlog = append([]byte(nil), b.backlog[excess:]...)
	}
	output := b.output
	b.mu.Unlock()
	_ = ShellData.Broadcast(ShellChunk{ShellID: id, Data: base64.StdEncoding.EncodeToString(data)})
	if output != nil {
		safeTerminalCallback(func() { output(data) })
	}
}

func (b *terminalBuffer) attach(fn func([]byte)) []byte {
	b.mu.Lock()
	b.output = fn
	backlog := append([]byte(nil), b.backlog...)
	b.mu.Unlock()
	return backlog
}

func (b *terminalBuffer) setClosed(fn func(string)) {
	b.mu.Lock()
	b.onClosed = fn
	b.mu.Unlock()
}

func (b *terminalBuffer) notify(reason string) {
	b.note.Do(func() {
		b.mu.Lock()
		fn := b.onClosed
		b.mu.Unlock()
		if fn != nil {
			safeTerminalCallback(func() { fn(reason) })
		}
	})
}
