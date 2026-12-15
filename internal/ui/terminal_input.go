package ui

import (
	"errors"
	"sync"
	"time"
)

// Terminal input is written from a dedicated goroutine, never from the UI
// thread.
//
// A PTY or SSH channel write blocks once the peer stops draining its window:
// `sleep 300`, a full-screen program stuck on a prompt, a saturated link, or a
// bastion that stopped forwarding. Writing straight from the key handler made
// the whole window stop repainting in exactly those cases, which reads as "the
// app froze". Queuing the bytes keeps the UI responsive and turns a jammed
// session into a bounded backlog instead of a hang.
const (
	terminalInputChunks = 256
	terminalInputBytes  = 1 << 20
	terminalInputIdle   = 90 * time.Second
)

func terminalInputBacklogErr() error {
	return errors.New(L("终端输入积压：远端暂未读取输入，已丢弃部分按键"))
}

// terminalInputQueue serializes writes for one terminal and restarts its
// writer lazily. It is safe to use from the UI thread while the writer runs.
type terminalInputQueue struct {
	mu       sync.Mutex
	ch       chan []byte
	running  bool
	bytes    int
	reported bool
	get      func() termWriter
	onErr    func(error)
}

func (q *terminalInputQueue) bind(get func() termWriter, onErr func(error)) {
	q.mu.Lock()
	q.get = get
	q.onErr = onErr
	q.mu.Unlock()
}

// push hands one chunk to the writer. It never blocks: a full queue reports a
// backlog once per burst so the toast does not repeat on every keystroke.
func (q *terminalInputQueue) push(b []byte) error {
	if len(b) == 0 {
		return nil
	}
	chunk := make([]byte, len(b))
	copy(chunk, b)

	q.mu.Lock()
	if q.ch == nil {
		q.ch = make(chan []byte, terminalInputChunks)
	}
	if q.bytes+len(chunk) > terminalInputBytes {
		report := !q.reported
		q.reported = true
		q.mu.Unlock()
		if report {
			return terminalInputBacklogErr()
		}
		return nil
	}
	q.bytes += len(chunk)
	start := !q.running
	q.running = true
	ch := q.ch
	select {
	case ch <- chunk:
		q.reported = false
	default:
		// The queue is full but the byte budget was not: many tiny chunks.
		q.bytes -= len(chunk)
		report := !q.reported
		q.reported = true
		q.mu.Unlock()
		if report {
			return terminalInputBacklogErr()
		}
		return nil
	}
	q.mu.Unlock()

	if start {
		go q.run(ch)
	}
	return nil
}

func (q *terminalInputQueue) run(ch chan []byte) {
	idle := time.NewTimer(terminalInputIdle)
	defer idle.Stop()
	for {
		select {
		case b := <-ch:
			q.mu.Lock()
			q.bytes -= len(b)
			get := q.get
			q.mu.Unlock()
			if get == nil {
				continue
			}
			w := get()
			if w == nil {
				continue
			}
			if err := w.Write(b); err != nil {
				q.fail(err)
				return
			}
			if !idle.Stop() {
				select {
				case <-idle.C:
				default:
				}
			}
			idle.Reset(terminalInputIdle)
		case <-idle.C:
			q.mu.Lock()
			// push sends while holding the same lock, so an empty channel here
			// means no chunk can be stranded by the writer exiting.
			if len(ch) > 0 {
				q.mu.Unlock()
				idle.Reset(terminalInputIdle)
				continue
			}
			q.running = false
			q.mu.Unlock()
			return
		}
	}
}

func (q *terminalInputQueue) fail(err error) {
	q.mu.Lock()
	q.running = false
	onErr := q.onErr
	q.mu.Unlock()
	if onErr != nil {
		onErr(err)
	}
}

// reset drops queued bytes. It is used when the shell behind the terminal is
// replaced, so input typed for the old session is not delivered to the new
// one.
func (q *terminalInputQueue) reset() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.ch == nil {
		return
	}
	for {
		select {
		case b := <-q.ch:
			q.bytes -= len(b)
		default:
			return
		}
	}
}
