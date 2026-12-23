package inputqueue

import (
	"errors"
	"sync"
	"time"

	"github.com/wuhen8/fletra/internal/i18n"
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
	maxChunks   = 256
	maxBytes    = 1 << 20
	idleTimeout = 90 * time.Second
)

func backlogErr() error {
	return errors.New(i18n.L("终端输入积压：远端暂未读取输入，已丢弃部分按键"))
}

func discardedErr() error {
	return errors.New(i18n.L("终端会话已结束，输入未发送"))
}

// Writer is the byte sink owned by a terminal or PTY session.
type Writer interface {
	Write([]byte) error
}

// writeChunk is one write. data is owned by the queue; w pins the
// writer the bytes belong to (a code block must not land in a shell that
// replaced the one it was started on); ack, when set, receives the result of
// the write so a background block runner can report a real failure.
type writeChunk struct {
	data []byte
	w    Writer
	ack  chan error
}

// Queue serializes writes for one terminal and restarts its
// writer lazily. It is safe to use from the UI thread while the writer runs.
type Queue struct {
	mu       sync.Mutex
	ch       chan writeChunk
	running  bool
	bytes    int
	reported bool
	// failing marks an error episode: a dead writer reports once, and the
	// next successful write re-arms it.
	failing bool
	get     func() Writer
	onErr   func(error)
}

// Bind installs the current-writer lookup and error callback used by Push.
func (q *Queue) Bind(get func() Writer, onErr func(error)) {
	q.mu.Lock()
	q.get = get
	q.onErr = onErr
	q.mu.Unlock()
}

// Push hands one chunk to the writer. It never blocks: a full queue reports a
// backlog once per jam so the toast does not repeat on every keystroke.
func (q *Queue) Push(b []byte) error {
	return q.enqueue(b, nil, nil)
}

// PushTo queues bytes for one specific writer instead of whatever the queue is
// currently bound to.
func (q *Queue) PushTo(w Writer, b []byte) error {
	return q.enqueue(b, w, nil)
}

// PushToSync queues bytes and waits for the write to finish, returning its
// error. Callers run on a background goroutine, so waiting cannot freeze the
// UI, and the wait keeps ordering: everything typed before the block goes out
// before it.
func (q *Queue) PushToSync(w Writer, b []byte) error {
	if len(b) == 0 {
		return nil
	}
	ack := make(chan error, 1)
	if err := q.enqueue(b, w, ack); err != nil {
		return err
	}
	return <-ack
}

func (q *Queue) enqueue(b []byte, w Writer, ack chan error) error {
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
	chunk := writeChunk{data: append([]byte(nil), b...), w: w, ack: ack}

	q.mu.Lock()
	if q.ch == nil {
		q.ch = make(chan writeChunk, maxChunks)
	}
	// An empty queue accepts one chunk of any size: a large paste is one
	// Write on the writer goroutine and must not be dropped just because it
	// exceeds the budget on its own.
	if q.bytes > 0 && q.bytes+len(chunk.data) > maxBytes {
		report := !q.reported
		q.reported = true
		q.mu.Unlock()
		// A caller waiting on an ack must hear that its bytes were dropped,
		// even inside a jam that already warned once.
		if report || ack != nil {
			return backlogErr()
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
			return backlogErr()
		}
		return nil
	}
	q.mu.Unlock()

	if start {
		go q.run(ch)
	}
	return nil
}

func (q *Queue) run(ch chan writeChunk) {
	idle := time.NewTimer(idleTimeout)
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
			idle.Reset(idleTimeout)
		case <-idle.C:
			q.mu.Lock()
			// Push sends while holding the same lock, so an empty channel here
			// means no chunk can be stranded by the writer exiting.
			if len(ch) > 0 {
				q.mu.Unlock()
				idle.Reset(idleTimeout)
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
func (q *Queue) settleLocked(ch chan writeChunk) {
	if q.bytes == 0 && len(ch) == 0 {
		q.reported = false
	}
}

// dropLocked discards queued chunks. A dead writer must not hand the input
// typed for one session to whatever shell is bound next, and a caller waiting
// on an ack must not hang forever.
func (q *Queue) dropLocked(err error) {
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

// Reset drops queued bytes. It is used when the shell behind the terminal is
// replaced, so input typed for the old session is not delivered to the new
// one.
func (q *Queue) Reset() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.dropLocked(discardedErr())
	q.failing = false
}
