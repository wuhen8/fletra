package serialport

import (
	"errors"
	"io"
	"time"

	"github.com/wuhen8/fletra/internal/model"
)

// ControlLine is a modem control output on the serial port.
type ControlLine int

const (
	LineDTR ControlLine = iota
	LineRTS
)

const defaultSerialBreak = 250 * time.Millisecond

var (
	errSerialClosed       = errors.New("serial port closed")
	errSerialDisconnected = errors.New("serial device disconnected")
)

// Port is the small, platform-independent surface the terminal needs.
type Port interface {
	io.ReadWriteCloser
	SetReadDeadline(time.Time) error
	Fd() uintptr
	ControlState() (dtr, rts bool)
	SetControlLine(line ControlLine, asserted bool) error
	SendBreak(duration time.Duration) error
}

// Open opens a serial device with the host's line settings.
func Open(device string, host model.HostConfig) (Port, error) {
	return open(device, host)
}
