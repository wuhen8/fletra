package main

import (
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"sync"
	"time"
)

type serialControlLine int

const (
	serialLineDTR serialControlLine = iota
	serialLineRTS
)

const defaultSerialBreak = 250 * time.Millisecond

// serialPort is the small, platform-independent surface the terminal needs.
// Unix implements it with poll(2)+termios, Windows with Win32 COM handles and
// DCB flow-control settings.
type serialPort interface {
	io.ReadWriteCloser
	SetReadDeadline(time.Time) error
	Fd() uintptr
	// ControlState reports the last known DTR/RTS output state. An
	// implementation that cannot query the lines returns its configured
	// defaults instead of failing the whole terminal.
	ControlState() (dtr, rts bool)
	SetControlLine(line serialControlLine, asserted bool) error
	SendBreak(duration time.Duration) error
}

var (
	errSerialClosed       = errors.New("serial port closed")
	errSerialDisconnected = errors.New("serial device disconnected")
)

// SerialShell is a raw serial-port terminal. It shares the terminal buffer
// and callbacks with Telnet but has no remote window size: resize changes
// only the local emulator dimensions.
type SerialShell struct {
	SID         string
	HostIDValue string
	device      string
	port        serialPort
	hub         *Hub

	buf     terminalBuffer
	writeMu sync.Mutex

	stateMu sync.Mutex
	dtr     bool
	rts     bool

	releasePort func()
	closeOnce   sync.Once
}

func (s *SerialShell) ID() string                          { return s.SID }
func (s *SerialShell) HostID() string                      { return s.HostIDValue }
func (s *SerialShell) Closed() bool                        { return s.buf.closed.Load() }
func (s *SerialShell) AttachOutput(fn func([]byte)) []byte { return s.buf.attach(fn) }
func (s *SerialShell) SetClosed(fn func(string))           { s.buf.setClosed(fn) }

var serialPortReservations sync.Map // map[string]bool

// serialPortKey keeps a device name stable regardless of the spelling the
// user typed. Windows accepts COM3, COM3: and \\.\COM3 as the same port.
func serialPortKey(device string) string {
	key := strings.TrimSpace(device)
	if runtime.GOOS == "windows" {
		key = strings.TrimSuffix(key, ":")
		key = strings.TrimPrefix(key, `\\.\`)
		key = strings.TrimPrefix(key, `\`)
		key = strings.ToUpper(key)
	}
	return key
}

// reserveSerialPort prevents two Fletra terminals from opening the same device.
// Windows also rejects the second CreateFile, but Unix drivers often permit
// multiple opens; an in-process reservation gives both platforms one clear
// error instead of two readers racing over the same wire.
func reserveSerialPort(device string) (func(), error) {
	key := serialPortKey(device)
	if key == "" {
		return nil, errors.New(L("请填写串口设备"))
	}
	if _, loaded := serialPortReservations.LoadOrStore(key, true); loaded {
		return nil, fmt.Errorf(L("串口已被其他终端占用：%s"), device)
	}
	var once sync.Once
	return func() {
		once.Do(func() { serialPortReservations.Delete(key) })
	}, nil
}

func (h *Hub) openSerialShell(host HostConfig, cols, rows int) (ShellInfo, error) {
	device := host.SerialPort
	if device == "" {
		return ShellInfo{}, errors.New(L("请填写串口设备"))
	}
	release, err := reserveSerialPort(device)
	if err != nil {
		return ShellInfo{}, err
	}
	port, err := openSerialDevice(device, host)
	if err != nil {
		release()
		return ShellInfo{}, fmt.Errorf(L("打开串口 %s 失败：%w"), device, err)
	}
	dtr, rts := port.ControlState()
	id := "se_" + itoa(int(h.shellSeq.Add(1)))
	s := &SerialShell{
		SID:         id,
		HostIDValue: host.ID,
		device:      device,
		port:        port,
		hub:         h,
		dtr:         dtr,
		rts:         rts,
		releasePort: release,
	}
	h.addTerminal(s)
	go s.readLoop()
	HostStatus.Broadcast(HostStatusEvent{HostID: host.ID, Status: "connected"})
	return ShellInfo{ShellID: id, HostID: host.ID}, nil
}

func (s *SerialShell) Write(data []byte) error {
	if s.Closed() {
		return errTerminalClosed
	}
	if len(data) == 0 {
		return nil
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	for len(data) > 0 {
		n, err := s.port.Write(data)
		if n > 0 {
			data = data[n:]
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
	}
	return nil
}

// Resize is a no-op at the wire level; serial lines do not negotiate a
// terminal geometry. The emulator is resized by the UI itself.
func (s *SerialShell) Resize(cols, rows int) error {
	if s.Closed() {
		return errTerminalClosed
	}
	return nil
}

func (s *SerialShell) ControlState() (dtr, rts bool) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.dtr, s.rts
}

func (s *SerialShell) SetDTR(asserted bool) error {
	return s.setControlLine(serialLineDTR, asserted)
}

func (s *SerialShell) SetRTS(asserted bool) error {
	return s.setControlLine(serialLineRTS, asserted)
}

func (s *SerialShell) setControlLine(line serialControlLine, asserted bool) error {
	if s.Closed() {
		return errTerminalClosed
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.port.SetControlLine(line, asserted); err != nil {
		return err
	}
	s.stateMu.Lock()
	switch line {
	case serialLineDTR:
		s.dtr = asserted
	case serialLineRTS:
		s.rts = asserted
	}
	s.stateMu.Unlock()
	return nil
}

// SendBreak holds the line in the break state for the requested duration.
// Callers on the UI thread should keep the duration short; 250 ms is the
// conventional serial-console default and is what the menu exposes.
func (s *SerialShell) SendBreak(duration time.Duration) error {
	if s.Closed() {
		return errTerminalClosed
	}
	if duration <= 0 {
		duration = defaultSerialBreak
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.port.SendBreak(duration)
}

func (s *SerialShell) readLoop() {
	buf := make([]byte, 32*1024)
	for {
		if s.Closed() {
			return
		}
		n, err := s.port.Read(buf)
		if n > 0 {
			s.buf.emit(s.SID, buf[:n])
		}
		if err != nil {
			if s.Closed() {
				return
			}
			reason := err.Error()
			switch {
			case errors.Is(err, io.EOF), errors.Is(err, errSerialClosed):
				reason = L("串口已关闭")
			case errors.Is(err, errSerialDisconnected):
				reason = L("串口已断开")
			}
			s.finish(reason)
			return
		}
	}
}

func (s *SerialShell) finish(reason string) {
	s.closeOnce.Do(func() {
		_ = s.port.Close()
		if s.releasePort != nil {
			s.releasePort()
		}
		s.buf.closed.Store(true)
		ShellClosedEvent.Broadcast(ShellClosed{ShellID: s.SID, Reason: reason})
		s.buf.notify(reason)
		if s.hub != nil {
			s.hub.removeTerminal(s.SID)
		}
		HostStatus.Broadcast(HostStatusEvent{HostID: s.HostIDValue, Status: "disconnected", Error: reason})
	})
}

func (s *SerialShell) Close() { s.finish(L("终端已关闭")) }
