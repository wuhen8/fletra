package agent

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/wuhen8/fletra/internal/agentproto"
	"github.com/wuhen8/fletra/internal/i18n"
)

const agentTerminalBacklogLimit = 256 << 10

type agentShellSend struct {
	kind string
	data []byte
	cols int
	rows int
}

// AgentShell is an interactive PTY session carried by MQTT. It implements the
// same small surface as an SSH Shell, so the terminal renderer, command dock,
// focus handling and close flow do not need a protocol switch.
type AgentShell struct {
	hub     *AgentHub
	hostID  string
	agentID string
	session string

	publish func(kind string, data []byte, cols, rows int, seq uint64) error
	sendCh  chan agentShellSend

	mu          sync.Mutex
	backlog     []byte
	output      func([]byte)
	onClosed    func(string)
	closed      bool
	closing     bool
	closeReason string
	closeOnce   sync.Once

	seq  uint64
	done chan struct{}
}

func newAgentShell(hub *AgentHub, hostID, agentID, session string) *AgentShell {
	s := &AgentShell{
		hub:     hub,
		hostID:  hostID,
		agentID: agentproto.NormalizeAgentID(agentID),
		session: session,
		sendCh:  make(chan agentShellSend, 128),
		done:    make(chan struct{}),
	}
	s.publish = func(kind string, data []byte, cols, rows int, seq uint64) error {
		return hub.publishPtyRequest(s.agentID, s.session, kind, data, cols, rows, seq)
	}
	return s
}

func (s *AgentShell) ID() string     { return s.session }
func (s *AgentShell) HostID() string { return s.hostID }

func (s *AgentShell) Write(data []byte) error {
	if len(data) == 0 {
		return nil
	}
	s.mu.Lock()
	closed := s.closed || s.closing
	s.mu.Unlock()
	if closed {
		return errTerminalClosed
	}
	chunk := make([]byte, len(data))
	copy(chunk, data)
	select {
	case s.sendCh <- agentShellSend{kind: agentproto.PtyInput, data: chunk}:
		return nil
	default:
		return errors.New(i18n.L("终端输入过快，请稍后重试"))
	}
}

func (s *AgentShell) Resize(cols, rows int) error {
	if cols < 2 {
		cols = 80
	}
	if rows < 2 {
		rows = 24
	}
	s.mu.Lock()
	closed := s.closed || s.closing
	s.mu.Unlock()
	if closed {
		return errTerminalClosed
	}
	select {
	case s.sendCh <- agentShellSend{kind: agentproto.PtyResize, cols: cols, rows: rows}:
		return nil
	default:
		return nil
	}
}

// AttachOutput installs the live output callback and returns the backlog
// collected while the UI was opening the tab.
func (s *AgentShell) AttachOutput(fn func([]byte)) []byte {
	s.mu.Lock()
	s.output = fn
	backlog := append([]byte(nil), s.backlog...)
	s.mu.Unlock()
	return backlog
}

func (s *AgentShell) SetClosed(fn func(string)) {
	s.mu.Lock()
	s.onClosed = fn
	closed := s.closed
	reason := s.closeReason
	s.mu.Unlock()
	if closed && fn != nil {
		fn(reason)
	}
}

func (s *AgentShell) Closed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

func (s *AgentShell) Close() {
	s.mu.Lock()
	if s.closed || s.closing {
		s.mu.Unlock()
		return
	}
	s.closing = true
	s.mu.Unlock()
	closeMsg := agentShellSend{kind: agentproto.PtyClose}
	select {
	case s.sendCh <- closeMsg:
		return
	case <-s.done:
		return
	default:
	}
	// The queue is full because buffered input is still draining. Wait a
	// short window instead of dropping the close frame: without it the
	// agent keeps the remote PTY alive until its own timeout.
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	select {
	case s.sendCh <- closeMsg:
	case <-s.done:
	case <-timer.C:
		s.markClosed(i18n.L("终端已关闭"))
	}
}

func (s *AgentShell) startSender() {
	go s.runSender()
}

func (s *AgentShell) runSender() {
	for {
		select {
		case <-s.done:
			return
		case item := <-s.sendCh:
			var seq uint64
			if item.kind == agentproto.PtyInput {
				s.seq++
				seq = s.seq
			}
			if err := s.publish(item.kind, item.data, item.cols, item.rows, seq); err != nil {
				s.markClosed(i18n.L("终端连接已中断：") + err.Error())
				return
			}
			if item.kind == agentproto.PtyClose {
				s.markClosed(i18n.L("终端已关闭"))
				return
			}
		}
	}
}

func (s *AgentShell) handleOutput(data []byte) {
	if len(data) == 0 {
		return
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.backlog = append(s.backlog, data...)
	if len(s.backlog) > agentTerminalBacklogLimit {
		excess := len(s.backlog) - agentTerminalBacklogLimit
		s.backlog = append([]byte(nil), s.backlog[excess:]...)
	}
	out := s.output
	s.mu.Unlock()
	if out != nil {
		safeShellCallback(func() { out(data) })
	}
}

// safeShellCallback keeps a UI callback panic from killing the MQTT dispatch
// goroutine that handed it terminal output.
func safeShellCallback(fn func()) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "fletra: agent terminal callback panic: %v\n", r)
		}
	}()
	fn()
}

func (s *AgentShell) markClosed(reason string) {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.closing = false
		s.closeReason = reason
		fn := s.onClosed
		s.mu.Unlock()
		close(s.done)
		if s.hub != nil {
			s.hub.removePtyShell(s.session, s)
		}
		if fn != nil {
			safeShellCallback(func() { fn(reason) })
		}
	})
}
