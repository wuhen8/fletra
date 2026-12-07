//go:build linux || darwin

package serialport

import (
	"errors"
	"os"
	"sync"
	"time"

	"github.com/wuhen8/fletra/internal/i18n"
	"github.com/wuhen8/fletra/internal/model"
	"golang.org/x/sys/unix"
)

// unixSerialPort keeps the raw termios configuration used by the existing
// Linux/macOS implementation and adds a bounded poll so Close can unblock a
// parked read. The terminal core only needs Read/Write/Close.
type unixSerialPort struct {
	file *os.File
	fd   int

	deadlineMu sync.Mutex
	deadline   time.Time

	closeOnce sync.Once
}

func (p *unixSerialPort) Fd() uintptr { return uintptr(p.fd) }

func (p *unixSerialPort) ControlState() (dtr, rts bool) {
	// The line state is queried live; if the driver does not expose it (a
	// pseudo-terminal in tests is a common case), report both asserted so the
	// menu still offers the two explicit transitions.
	var bits int
	if value, err := unix.IoctlGetInt(p.fd, unix.TIOCMGET); err == nil {
		bits = value
		return bits&unix.TIOCM_DTR != 0, bits&unix.TIOCM_RTS != 0
	}
	return true, true
}

func (p *unixSerialPort) SetControlLine(line ControlLine, asserted bool) error {
	var op uint
	var bit int
	switch line {
	case LineDTR:
		bit = unix.TIOCM_DTR
	case LineRTS:
		bit = unix.TIOCM_RTS
	default:
		return errors.New(i18n.L("不支持的串口控制线"))
	}
	if asserted {
		op = unix.TIOCMBIS
	} else {
		op = unix.TIOCMBIC
	}
	if err := unix.IoctlSetInt(p.fd, op, bit); err != nil {
		return err
	}
	return nil
}

func (p *unixSerialPort) SendBreak(duration time.Duration) error {
	if duration <= 0 {
		duration = defaultSerialBreak
	}
	if err := unix.IoctlSetInt(p.fd, unix.TIOCSBRK, 0); err != nil {
		return err
	}
	timer := time.NewTimer(duration)
	defer timer.Stop()
	<-timer.C
	if err := unix.IoctlSetInt(p.fd, unix.TIOCCBRK, 0); err != nil {
		return err
	}
	return nil
}

func (p *unixSerialPort) SetReadDeadline(t time.Time) error {
	p.deadlineMu.Lock()
	p.deadline = t
	p.deadlineMu.Unlock()
	return nil
}

func (p *unixSerialPort) Read(buf []byte) (int, error) {
	for {
		timeout := 200 * time.Millisecond
		p.deadlineMu.Lock()
		deadline := p.deadline
		p.deadlineMu.Unlock()
		if !deadline.IsZero() {
			remaining := time.Until(deadline)
			if remaining <= 0 {
				return 0, os.ErrDeadlineExceeded
			}
			if remaining < timeout {
				timeout = remaining
			}
		}
		ms := int(timeout / time.Millisecond)
		if ms < 1 {
			ms = 1
		}
		fds := []unix.PollFd{{Fd: int32(p.fd), Events: unix.POLLIN}}
		n, err := unix.Poll(fds, ms)
		if err != nil {
			if err == unix.EINTR {
				continue
			}
			return 0, err
		}
		if n == 0 {
			if !deadline.IsZero() && !time.Now().Before(deadline) {
				return 0, os.ErrDeadlineExceeded
			}
			return 0, nil
		}
		if fds[0].Revents&(unix.POLLHUP|unix.POLLNVAL) != 0 {
			return 0, errSerialDisconnected
		}
		if fds[0].Revents&unix.POLLIN == 0 {
			if fds[0].Revents&unix.POLLERR != 0 {
				return 0, errSerialDisconnected
			}
			continue
		}
		nr, err := p.file.Read(buf)
		if nr > 0 {
			return nr, nil
		}
		if err != nil {
			if errors.Is(err, os.ErrClosed) {
				return 0, errSerialClosed
			}
			return 0, err
		}
		return 0, nil
	}
}

func (p *unixSerialPort) Write(buf []byte) (int, error) {
	return p.file.Write(buf)
}

func (p *unixSerialPort) Close() error {
	var err error
	p.closeOnce.Do(func() {
		err = p.file.Close()
	})
	if err != nil && !errors.Is(err, os.ErrClosed) {
		return err
	}
	return nil
}

func open(device string, host model.HostConfig) (Port, error) {
	f, err := os.OpenFile(device, os.O_RDWR|unix.O_NOCTTY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	fd := int(f.Fd())
	t, err := GetTermios(fd)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	configureSerialTermios(t, host)
	if err := setSerialTermios(fd, t); err != nil {
		_ = f.Close()
		return nil, err
	}
	// Reads are blocking after configuration; the reader goroutine needs a
	// parked read rather than a busy non-blocking loop.
	if err := unix.SetNonblock(fd, false); err != nil {
		_ = f.Close()
		return nil, err
	}
	return &unixSerialPort{file: f, fd: fd}, nil
}

func configureSerialTermios(t *unix.Termios, host model.HostConfig) {
	t.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP |
		unix.INLCR | unix.IGNCR | unix.ICRNL
	t.Iflag |= unix.IGNPAR
	t.Oflag &^= unix.OPOST
	t.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
	t.Cflag &^= unix.CSIZE | unix.PARENB | unix.PARODD | unix.CSTOPB | unix.CRTSCTS
	t.Cflag |= unix.CREAD | unix.CLOCAL
	switch host.SerialDataBits {
	case 5:
		t.Cflag |= unix.CS5
	case 6:
		t.Cflag |= unix.CS6
	case 7:
		t.Cflag |= unix.CS7
	default:
		t.Cflag |= unix.CS8
	}
	if host.SerialStopBits == 2 {
		t.Cflag |= unix.CSTOPB
	}
	switch host.SerialParity {
	case model.SerialParityOdd:
		t.Cflag |= unix.PARENB | unix.PARODD
		t.Iflag |= unix.INPCK
	case model.SerialParityEven:
		t.Cflag |= unix.PARENB
		t.Iflag |= unix.INPCK
	}
	t.Iflag &^= unix.IXON | unix.IXOFF | unix.IXANY
	switch host.SerialFlow {
	case model.SerialFlowHardware:
		t.Cflag |= unix.CRTSCTS
	case model.SerialFlowSoftware:
		t.Iflag |= unix.IXON | unix.IXOFF
	}
	t.Cc[unix.VMIN] = 1
	t.Cc[unix.VTIME] = 0
	_ = applySerialSpeed(t, host.SerialBaud)
}
