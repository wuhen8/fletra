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

func terminalInputDiscardedErr() error {
	return errors.New(L("终端会话已结束，输入未发送"))
}

// terminalInputChunk is one write. data is owned by the queue; w pins the
// writer the bytes belong to (a code block must not land in a shell that
// replaced the one it was started on); ack, when set, receives the result of
// the write so a background block runner can report a real failure.
type terminalInputChunk struct {
	data []byte
	w    termWriter
	ack  chan error
}

// terminalInputQueue serializes writes for one terminal and restarts its
// writer lazily. It is safe to use from the UI thread while the writer runs.
type terminalInputQueue struct {
	mu       sync.Mutex
	ch       chan terminalInputChunk
	running  bool
	bytes    int
	reported bool
	// failing marks an error episode: a dead writer reports once, and the
	// next successful write re-arms it.
	failing bool
	get     func() termWriter
	onErr   func(error)
}

func (q *terminalInputQueue) bind(get func() termWriter, onErr func(error)) {
	q.mu.Lock()
	q.get = get
	q.onErr = onErr
	q.mu.Unlock()
}

// push hands one chunk to the writer. It never blocks: a full queue reports a
// backlog once per jam so the toast does not repeat on every keystroke.
func (q *terminalInputQueue) push(b []byte) error {
	return q.enqueue(b, nil, nil)
}

// pushTo queues bytes for one specific writer instead of whatever the queue is
// currently bound to.
func (q *terminalInputQueue) pushTo(w termWriter, b []byte) error {
	return q.enqueue(b, w, nil)
}

// pushToSync queues bytes and waits for the write to finish, returning its
// error. Callers run on a background goroutine, so waiting cannot freeze the
// UI, and the wait keeps ordering: everything typed before the block goes out
// before it.
func (q *terminalInputQueue) pushToSync(w termWriter, b []byte) error {
	if len(b) == 0 {
		return nil
	}
	ack := make(chan error, 1)
	if err := q.enqueue(b, w, ack); err != nil {
		return err
	}
	return <-ack
}

func (q *terminalInputQueue) enqueue(b []byte, w termWriter, ack chan error) error {
	if len(b) == 0 {
		return nil
	}
	if w == nil {
		q.mu.Lock()
		if q.get != nil {
			w = q.get()
		}
		q.mu.Unlock()
	}
	chunk := terminalInputChunk{data: append([]byte(nil), b...), w: w, ack: ack}

	q.mu.Lock()
	if q.ch == nil {
		q.ch = make(chan terminalInputChunk, terminalInputChunks)
	}
	// An empty queue accepts one chunk of any size: a large paste is one
	// Write on the writer goroutine and must not be dropped just because it
	// exceeds the budget on its own.
	if q.bytes > 0 && q.bytes+len(chunk.data) > terminalInputBytes {
		report := !q.reported
		q.reported = true
		q.mu.Unlock()
		// A caller waiting on an ack must hear that its bytes were dropped,
		// even inside a jam that already warned once.
		if report || ack != nil {
			return terminalInputBacklogErr()
		}
		return nil
	}
	q.bytes += len(chunk.data)
	start := !q.running
	q.running = true
	ch := q.ch
	select {
	case ch <- chunk:
	default:
		// The queue is full but the byte budget was not: many tiny chunks.
		q.bytes -= len(chunk.data)
		report := !q.reported
		q.reported = true
		q.mu.Unlock()
		// A caller waiting on an ack must hear that its bytes were dropped,
		// even inside a jam that already warned once.
		if report || ack != nil {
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

func (q *terminalInputQueue) run(ch chan terminalInputChunk) {
	idle := time.NewTimer(terminalInputIdle)
	defer idle.Stop()
	for {
		select {
		case c := <-ch:
			q.mu.Lock()
			q.bytes -= len(c.data)
			q.mu.Unlock()
			w := c.w
			var err error
			if w != nil {
				err = w.Write(c.data)
			}
			if c.ack != nil {
				c.ack <- err
			}
			q.mu.Lock()
			if err != nil {
				report := !q.failing
				q.failing = true
				onErr := q.onErr
				q.mu.Unlock()
				if report && onErr != nil {
					onErr(err)
				}
			} else {
				q.failing = false
				q.settleLocked(ch)
				q.mu.Unlock()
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
			q.reported = false
			q.mu.Unlock()
			return
		}
	}
}

// settleLocked clears the backlog flag once every queued chunk has been
// handed to the writer. A jam that keeps refilling the queue therefore warns
// exactly once, and a later jam warns again.
func (q *terminalInputQueue) settleLocked(ch chan terminalInputChunk) {
	if q.bytes == 0 && len(ch) == 0 {
		q.reported = false
	}
}

// dropLocked discards queued chunks. A dead writer must not hand the input
// typed for one session to whatever shell is bound next, and a caller waiting
// on an ack must not hang forever.
func (q *terminalInputQueue) dropLocked(err error) {
	if q.ch != nil {
		for {
			select {
			case c := <-q.ch:
				q.bytes -= len(c.data)
				if c.ack != nil {
					c.ack <- err
				}
			default:
				q.bytes = 0
				q.reported = false
				return
			}
		}
	}
	q.bytes = 0
	q.reported = false
}

// reset drops queued bytes. It is used when the shell behind the terminal is
// replaced, so input typed for the old session is not delivered to the new
// one.
func (q *terminalInputQueue) reset() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.dropLocked(terminalInputDiscardedErr())
	q.failing = false
}
