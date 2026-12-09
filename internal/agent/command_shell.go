package agent

import (
	"context"
	"github.com/wuhen8/fletra/internal/agentproto"
	"github.com/wuhen8/fletra/internal/i18n"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const agentCommandBacklogLimit = 256 << 10

const CommandPrompt = "\x1b[38;5;111m$\x1b[0m "

// AgentCommandShell is the line-oriented Agent terminal. Each Enter sends one
// signed command through the existing one-shot protocol; the UI reuses the
// normal terminal canvas. It deliberately does not inspect pty capability or
// pre-screen commands: the Agent decides what it supports, and unsupported
// commands simply wait for the normal command timeout.
type AgentCommandShell struct {
	hub     *AgentHub
	hostID  string
	agentID string
	session string

	mu          sync.Mutex
	backlog     []byte
	output      func([]byte)
	onClosed    func(string)
	closed      bool
	closeReason string
	closeOnce   sync.Once

	line      []byte
	history   []string
	histIndex int
	busy      bool
	runCancel context.CancelFunc
}

func newAgentCommandShell(hub *AgentHub, hostID, agentID, session string) *AgentCommandShell {
	s := &AgentCommandShell{
		hub:     hub,
		hostID:  hostID,
		agentID: agentproto.NormalizeAgentID(agentID),
		session: session,
	}
	s.mu.Lock()
	s.appendLocked([]byte(CommandPrompt))
	s.mu.Unlock()
	return s
}

func (s *AgentCommandShell) ID() string     { return s.session }
func (s *AgentCommandShell) HostID() string { return s.hostID }

func (s *AgentCommandShell) Write(data []byte) error {
	if len(data) == 0 {
		return nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errTerminalClosed
	}
	out, run := s.feedLocked(data)
	s.mu.Unlock()
	s.emit(out)
	if run != "" {
		go s.execute(run)
	}
	return nil
}

func (s *AgentCommandShell) Resize(cols, rows int) error {
	return nil
}

func (s *AgentCommandShell) AttachOutput(fn func([]byte)) []byte {
	s.mu.Lock()
	s.output = fn
	backlog := append([]byte(nil), s.backlog...)
	s.mu.Unlock()
	return backlog
}

func (s *AgentCommandShell) SetClosed(fn func(string)) {
	s.mu.Lock()
	s.onClosed = fn
	closed := s.closed
	reason := s.closeReason
	s.mu.Unlock()
	if closed && fn != nil {
		fn(reason)
	}
}

func (s *AgentCommandShell) Closed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

func (s *AgentCommandShell) Close() {
	s.markClosed(i18n.L("命令终端已关闭"))
	s.hub.removeCommandShell(s.session)
}

func (s *AgentCommandShell) markClosed(reason string) {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.closeReason = reason
		cancel := s.runCancel
		s.runCancel = nil
		fn := s.onClosed
		s.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		if fn != nil {
			fn(reason)
		}
	})
}

func (s *AgentCommandShell) emit(data []byte) {
	if len(data) == 0 {
		return
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.appendLocked(data)
	out := s.output
	s.mu.Unlock()
	if out != nil {
		out(data)
	}
}

func (s *AgentCommandShell) appendLocked(data []byte) {
	s.backlog = append(s.backlog, data...)
	if len(s.backlog) > agentCommandBacklogLimit {
		excess := len(s.backlog) - agentCommandBacklogLimit
		s.backlog = append([]byte(nil), s.backlog[excess:]...)
	}
}

func (s *AgentCommandShell) feedLocked(data []byte) ([]byte, string) {
	var out []byte
	var run string
	for i := 0; i < len(data); i++ {
		b := data[i]
		switch b {
		case '\r', '\n':
			if b == '\r' && i+1 < len(data) && data[i+1] == '\n' {
				i++
			}
			out = append(out, '\r', '\n')
			line := strings.TrimSpace(string(s.line))
			s.line = nil
			s.histIndex = len(s.history)
			if line != "" {
				s.history = append(s.history, line)
				if len(s.history) > 200 {
					s.history = append([]string(nil), s.history[len(s.history)-200:]...)
				}
				s.histIndex = len(s.history)
			}
			if line == "" {
				out = append(out, []byte(CommandPrompt)...)
				continue
			}
			if s.busy {
				// A real terminal buffers input while the foreground command
				// is running. Keep this one-shot client quiet instead of
				// printing a client-specific notice.
				continue
			}
			s.busy = true
			run = line
		case 0x7f, 0x08:
			s.line = deleteLastRune(s.line)
			out = append(out, s.redrawLocked()...)
		case 0x03:
			s.line = nil
			out = append(out, []byte("^C\r\n")...)
			out = append(out, []byte(CommandPrompt)...)
		case 0x15:
			s.line = nil
			out = append(out, s.redrawLocked()...)
		case 0x0c:
			s.line = nil
			out = append(out, []byte("\x1b[2J\x1b[H"+CommandPrompt)...)
		case 0x1b:
			if i+1 < len(data) && data[i+1] == '[' {
				j := i + 2
				for j < len(data) && (data[j] < 0x40 || data[j] > 0x7e) {
					j++
				}
				if j < len(data) {
					switch data[j] {
					case 'A':
						if len(s.history) > 0 {
							if s.histIndex > 0 {
								s.histIndex--
							}
							s.line = []byte(s.history[s.histIndex])
							out = append(out, s.redrawLocked()...)
						}
					case 'B':
						if s.histIndex < len(s.history)-1 {
							s.histIndex++
							s.line = []byte(s.history[s.histIndex])
						} else {
							s.histIndex = len(s.history)
							s.line = nil
						}
						out = append(out, s.redrawLocked()...)
					}
					i = j
					continue
				}
			}
			i++
		case '\t':
			// No remote shell or completion engine in one-shot mode.
		default:
			if b < 0x20 {
				continue
			}
			s.line = append(s.line, b)
			out = append(out, s.redrawLocked()...)
		}
	}
	return out, run
}

func (s *AgentCommandShell) redrawLocked() []byte {
	return []byte("\r\x1b[2K" + CommandPrompt + string(s.line))
}

func deleteLastRune(line []byte) []byte {
	if len(line) == 0 {
		return line
	}
	r, size := utf8.DecodeLastRune(line)
	if r == utf8.RuneError || size <= 0 {
		return line[:len(line)-1]
	}
	return line[:len(line)-size]
}

// terminalizeCommandText turns a one-shot command's bare LF line endings into
// CRLF. A real PTY applies ONLCR; the MQTT command protocol returns raw shell
// output, so without this the terminal cursor advances but never returns to
// column zero, producing a staircase.
func terminalizeCommandText(text string) string {
	if !strings.ContainsRune(text, '\n') {
		return text
	}
	var b strings.Builder
	b.Grow(len(text) + 16)
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' && (i == 0 || text[i-1] != '\r') {
			b.WriteByte('\r')
		}
		b.WriteByte(text[i])
	}
	return b.String()
}

func (s *AgentCommandShell) execute(cmd string) {
	timeoutSec := s.hub.store.Settings().MQTTCommandTimeoutSec
	if timeoutSec <= 0 {
		timeoutSec = 30
	}
	if timeoutSec > 3600 {
		timeoutSec = 3600
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSec+5)*time.Second)
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		cancel()
		return
	}
	s.runCancel = cancel
	s.mu.Unlock()
	defer cancel()
	res, err := s.hub.SendCommand(ctx, s.agentID, cmd, timeoutSec)

	var out []byte
	if err != nil {
		out = append(out, []byte("\x1b[38;5;203m"+i18n.L("执行失败：")+err.Error()+"\x1b[0m\r\n")...)
	} else {
		if res.Output != "" {
			text := terminalizeCommandText(res.Output)
			out = append(out, []byte(text)...)
			if !strings.HasSuffix(text, "\n") && !strings.HasSuffix(text, "\r") {
				out = append(out, '\r', '\n')
			}
		}
		if strings.TrimSpace(res.Error) != "" {
			color := "\x1b[38;5;245m"
			if res.ExitCode != 0 {
				color = "\x1b[38;5;203m"
			}
			msg := terminalizeCommandText(strings.TrimRight(res.Error, "\r\n"))
			out = append(out, []byte(color+msg+"\x1b[0m\r\n")...)
		}
	}

	s.mu.Lock()
	s.runCancel = nil
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.busy = false
	s.mu.Unlock()
	s.emit(out)
	s.emit([]byte(CommandPrompt))
}
