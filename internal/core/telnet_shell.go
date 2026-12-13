package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"
)

// Telnet command and option bytes. Only a small, standard set is negotiated:
// terminal type, window size, suppress-go-ahead, binary and server echo.
const (
	telnetIAC      = 255
	telnetDONT     = 254
	telnetDO       = 253
	telnetWONT     = 252
	telnetWILL     = 251
	telnetSB       = 250
	telnetSE       = 240
	telnetOptBIN   = 0
	telnetOptECHO  = 1
	telnetOptSGA   = 3
	telnetOptTTYPE = 24
	telnetOptNAWS  = 31
	telnetOptLM    = 34
)

// TelnetShell is a raw TCP terminal with enough RFC 854 negotiation for
// interactive shells. It intentionally does not try to guess login prompts or
// store credentials: the remote server drives the conversation.
type TelnetShell struct {
	SID         string
	HostIDValue string
	addr        string
	conn        net.Conn
	hub         *Hub

	buf terminalBuffer

	writeMu sync.Mutex
	sizeMu  sync.Mutex
	cols    int
	rows    int

	willMu  sync.Mutex
	willing map[byte]bool
	doing   map[byte]bool

	closeOnce sync.Once
}

func (s *TelnetShell) ID() string                          { return s.SID }
func (s *TelnetShell) HostID() string                      { return s.HostIDValue }
func (s *TelnetShell) Closed() bool                        { return s.buf.closed.Load() }
func (s *TelnetShell) AttachOutput(fn func([]byte)) []byte { return s.buf.attach(fn) }
func (s *TelnetShell) SetClosed(fn func(string))           { s.buf.setClosed(fn) }

func (h *Hub) openTelnetShell(ctx context.Context, host HostConfig, cols, rows int) (ShellInfo, error) {
	if cols < 2 {
		cols = 80
	}
	if rows < 2 {
		rows = 24
	}
	timeout := time.Duration(h.store.Settings().ConnectTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	dialCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	d := net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	conn, err := d.DialContext(dialCtx, "tcp", hostAddress(host))
	if err != nil {
		return ShellInfo{}, fmt.Errorf(L("连接 Telnet %s 失败：%w"), hostAddress(host), err)
	}
	id := "tn_" + strconv.Itoa(int(h.shellSeq.Add(1)))
	s := &TelnetShell{
		SID:         id,
		HostIDValue: host.ID,
		addr:        hostAddress(host),
		conn:        conn,
		hub:         h,
		cols:        cols,
		rows:        rows,
		willing:     map[byte]bool{},
		doing:       map[byte]bool{},
	}
	h.addTerminal(s)
	s.begin()
	go s.readLoop()
	HostStatus.Broadcast(HostStatusEvent{HostID: host.ID, Status: "connected"})
	return ShellInfo{ShellID: id, HostID: host.ID}, nil
}

func (s *TelnetShell) begin() {
	// Offer the options a normal xterm-style client supports, and ask the
	// server to suppress go-ahead and echo our input.
	_ = s.sendCommand(telnetWILL, telnetOptTTYPE)
	_ = s.sendCommand(telnetWILL, telnetOptNAWS)
	_ = s.sendCommand(telnetWILL, telnetOptSGA)
	_ = s.sendCommand(telnetWILL, telnetOptBIN)
	_ = s.sendCommand(telnetDO, telnetOptSGA)
	_ = s.sendCommand(telnetDO, telnetOptBIN)
	_ = s.sendCommand(telnetDO, telnetOptECHO)
	_ = s.sendWindowSize()
}

func (s *TelnetShell) sendCommand(cmd, opt byte) error {
	return s.writeRaw([]byte{telnetIAC, cmd, opt})
}

func (s *TelnetShell) writeRaw(p []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	// net.Conn writes have no context. A peer that stops reading must not
	// block the UI goroutine forever; fail the write and let the read side
	// report the broken session.
	_ = s.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	defer func() { _ = s.conn.SetWriteDeadline(time.Time{}) }()
	_, err := s.conn.Write(p)
	return err
}

// Write sends user input. A literal 0xff is escaped as IAC IAC as Telnet
// requires for binary data.
func (s *TelnetShell) Write(data []byte) error {
	if s.Closed() {
		return errTerminalClosed
	}
	if len(data) == 0 {
		return nil
	}
	out := make([]byte, 0, len(data))
	for _, b := range data {
		if b == telnetIAC {
			out = append(out, telnetIAC, telnetIAC)
		} else {
			out = append(out, b)
		}
	}
	return s.writeRaw(out)
}

func (s *TelnetShell) Resize(cols, rows int) error {
	if s.Closed() {
		return errTerminalClosed
	}
	if cols < 2 {
		cols = 80
	}
	if rows < 2 {
		rows = 24
	}
	s.sizeMu.Lock()
	s.cols, s.rows = cols, rows
	s.sizeMu.Unlock()
	return s.sendWindowSize()
}

func (s *TelnetShell) sendWindowSize() error {
	s.sizeMu.Lock()
	cols, rows := s.cols, s.rows
	s.sizeMu.Unlock()
	w, h := uint16(cols), uint16(rows)
	payload := []byte{
		telnetIAC, telnetSB, telnetOptNAWS,
		byte(w >> 8), byte(w), byte(h >> 8), byte(h),
		telnetIAC, telnetSE,
	}
	return s.writeRaw(payload)
}

func (s *TelnetShell) readLoop() {
	defer func() {
		if r := recover(); r != nil {
			s.finish(fmt.Sprintf("%v", r))
		}
	}()
	buf := make([]byte, 32*1024)
	parser := telnetParser{}
	for {
		n, err := s.conn.Read(buf)
		if n > 0 {
			parser.feed(buf[:n], s)
		}
		if err != nil {
			if s.Closed() {
				return
			}
			reason := err.Error()
			if errors.Is(err, net.ErrClosed) {
				reason = L("连接已关闭")
			}
			s.finish(reason)
			return
		}
	}
}

func (s *TelnetShell) finish(reason string) {
	s.closeOnce.Do(func() {
		_ = s.conn.Close()
		s.buf.closed.Store(true)
		ShellClosedEvent.Broadcast(ShellClosed{ShellID: s.SID, Reason: reason})
		s.buf.notify(reason)
		if s.hub != nil {
			s.hub.removeTerminal(s.SID)
		}
		HostStatus.Broadcast(HostStatusEvent{HostID: s.HostIDValue, Status: "disconnected", Error: reason})
	})
}

func (s *TelnetShell) Close() { s.finish(L("终端已关闭")) }

// telnetParser is a small byte-state machine. Negotiation bytes never reach
// the emulator; ordinary data is flushed in batches.
type telnetParser struct {
	state       int
	cmd         byte
	opt         byte
	sub         []byte
	subOverflow bool
	out         []byte
}

// A Telnet server could keep a subnegotiation open forever. Keep enough
// payload for terminal-type negotiation and discard the rest instead of
// letting a misbehaving peer grow this buffer without bound.
const maxTelnetSubnegotiation = 4096

const (
	telnetStateData = iota
	telnetStateIAC
	telnetStateOption
	telnetStateSub
	telnetStateSubIAC
)

func (p *telnetParser) feed(data []byte, s *TelnetShell) {
	for _, b := range data {
		switch p.state {
		case telnetStateData:
			if b == telnetIAC {
				p.state = telnetStateIAC
			} else {
				p.out = append(p.out, b)
			}
		case telnetStateIAC:
			switch b {
			case telnetIAC:
				p.out = append(p.out, telnetIAC)
				p.state = telnetStateData
			case telnetWILL, telnetWONT, telnetDO, telnetDONT:
				p.cmd = b
				p.state = telnetStateOption
			case telnetSB:
				p.sub = p.sub[:0]
				p.subOverflow = false
				p.state = telnetStateSub
			default:
				// NOP, GA, AYT and friends need no reply.
				p.state = telnetStateData
			}
		case telnetStateOption:
			p.opt = b
			p.state = telnetStateData
			s.negotiate(p.cmd, p.opt)
		case telnetStateSub:
			if b == telnetIAC {
				p.state = telnetStateSubIAC
			} else if len(p.sub) < maxTelnetSubnegotiation {
				p.sub = append(p.sub, b)
			} else {
				p.subOverflow = true
			}
		case telnetStateSubIAC:
			if b == telnetSE {
				if !p.subOverflow {
					s.handleSubnegotiation(p.sub)
				}
				p.sub = p.sub[:0]
				p.subOverflow = false
				p.state = telnetStateData
			} else if b == telnetIAC {
				if len(p.sub) < maxTelnetSubnegotiation {
					p.sub = append(p.sub, telnetIAC)
				} else {
					p.subOverflow = true
				}
				p.state = telnetStateSub
			} else {
				// Ignore malformed subnegotiation payload.
				p.state = telnetStateSub
			}
		}
	}
	p.flush(s)
}

func (p *telnetParser) flush(s *TelnetShell) {
	if len(p.out) == 0 {
		return
	}
	s.buf.emit(s.SID, p.out)
	p.out = p.out[:0]
}

func (s *TelnetShell) negotiate(cmd, opt byte) {
	s.willMu.Lock()
	defer s.willMu.Unlock()
	switch cmd {
	case telnetWILL:
		switch opt {
		case telnetOptECHO, telnetOptSGA, telnetOptBIN:
			if !s.doing[opt] {
				s.doing[opt] = true
				_ = s.sendCommand(telnetDO, opt)
			}
		default:
			_ = s.sendCommand(telnetDONT, opt)
		}
	case telnetWONT:
		if s.doing[opt] {
			delete(s.doing, opt)
			_ = s.sendCommand(telnetDONT, opt)
		}
	case telnetDO:
		switch opt {
		case telnetOptTTYPE, telnetOptNAWS, telnetOptSGA, telnetOptBIN:
			if !s.willing[opt] {
				s.willing[opt] = true
				_ = s.sendCommand(telnetWILL, opt)
			}
		default:
			_ = s.sendCommand(telnetWONT, opt)
		}
		if opt == telnetOptNAWS {
			_ = s.sendWindowSize()
		}
	case telnetDONT:
		if s.willing[opt] {
			delete(s.willing, opt)
			_ = s.sendCommand(telnetWONT, opt)
		}
	}
}

func (s *TelnetShell) handleSubnegotiation(payload []byte) {
	if len(payload) < 2 || payload[0] != telnetOptTTYPE || payload[1] != 1 {
		return
	}
	// RFC 1091 terminal-type SEND: answer with a fixed xterm type.
	term := []byte("xterm-256color")
	reply := []byte{telnetIAC, telnetSB, telnetOptTTYPE, 0}
	reply = append(reply, term...)
	reply = append(reply, telnetIAC, telnetSE)
	_ = s.writeRaw(reply)
}
