//go:build windows

package serialport

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/wuhen8/fletra/internal/i18n"
	"github.com/wuhen8/fletra/internal/model"
	"golang.org/x/sys/windows"
)

// DCB flag masks. x/sys/windows exposes the DTR/RTS control values but not the
// individual flag bits, so keep them here next to the SetCommState call.
const (
	dcbBinary           = 0x0001
	dcbParity           = 0x0002
	dcbOutxCtsFlow      = 0x0004
	dcbOutxDsrFlow      = 0x0008
	dcbDtrControlMask   = 0x0030
	dcbDsrSensitivity   = 0x0040
	dcbTXContinueOnXoff = 0x0080
	dcbOutX             = 0x0100
	dcbInX              = 0x0200
	dcbErrorChar        = 0x0400
	dcbNull             = 0x0800
	dcbRtsControlMask   = 0x3000
	dcbAbortOnError     = 0x4000
)

type windowsSerialPort struct {
	handle windows.Handle

	closeOnce sync.Once
	closed    atomic.Bool
	dtr       atomic.Bool
	rts       atomic.Bool

	deadlineMu sync.Mutex
	deadline   time.Time
}

func (p *windowsSerialPort) Fd() uintptr { return uintptr(p.handle) }

func (p *windowsSerialPort) ControlState() (dtr, rts bool) {
	return p.dtr.Load(), p.rts.Load()
}

func (p *windowsSerialPort) SetControlLine(line ControlLine, asserted bool) error {
	if p.closed.Load() {
		return errSerialClosed
	}
	var function uint32
	switch line {
	case LineDTR:
		function = windows.SETDTR
		if !asserted {
			function = windows.CLRDTR
		}
	case LineRTS:
		function = windows.SETRTS
		if !asserted {
			function = windows.CLRRTS
		}
	default:
		return errors.New(i18n.L("不支持的串口控制线"))
	}
	if err := windows.EscapeCommFunction(p.handle, function); err != nil {
		return err
	}
	if line == LineDTR {
		p.dtr.Store(asserted)
	} else {
		p.rts.Store(asserted)
	}
	return nil
}

func (p *windowsSerialPort) SendBreak(duration time.Duration) error {
	if p.closed.Load() {
		return errSerialClosed
	}
	if duration <= 0 {
		duration = defaultSerialBreak
	}
	if err := windows.SetCommBreak(p.handle); err != nil {
		return err
	}
	timer := time.NewTimer(duration)
	defer timer.Stop()
	<-timer.C
	if err := windows.ClearCommBreak(p.handle); err != nil {
		return err
	}
	return nil
}

func (p *windowsSerialPort) SetReadDeadline(t time.Time) error {
	p.deadlineMu.Lock()
	p.deadline = t
	p.deadlineMu.Unlock()
	return nil
}

func (p *windowsSerialPort) Read(buf []byte) (int, error) {
	if p.closed.Load() {
		return 0, errSerialClosed
	}
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(event)
	overlapped := &windows.Overlapped{HEvent: event}
	var read uint32
	err = windows.ReadFile(p.handle, buf, &read, overlapped)
	if err == windows.ERROR_IO_PENDING {
		err = windows.GetOverlappedResult(p.handle, overlapped, &read, true)
	}
	if err != nil {
		if errors.Is(err, windows.ERROR_OPERATION_ABORTED) || p.closed.Load() {
			return int(read), errSerialClosed
		}
		if serialWindowsDisconnected(err) {
			return int(read), errSerialDisconnected
		}
		return int(read), err
	}
	if read == 0 {
		// COMMTIMEOUTS expired without a byte. The terminal loop treats this
		// as a bounded idle read and polls again.
		return 0, nil
	}
	return int(read), nil
}

func (p *windowsSerialPort) Write(buf []byte) (int, error) {
	if p.closed.Load() {
		return 0, errSerialClosed
	}
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(event)
	overlapped := &windows.Overlapped{HEvent: event}
	var written uint32
	err = windows.WriteFile(p.handle, buf, &written, overlapped)
	if err == windows.ERROR_IO_PENDING {
		err = windows.GetOverlappedResult(p.handle, overlapped, &written, true)
	}
	if err != nil {
		if errors.Is(err, windows.ERROR_OPERATION_ABORTED) || p.closed.Load() {
			return int(written), errSerialClosed
		}
		if serialWindowsDisconnected(err) {
			return int(written), errSerialDisconnected
		}
		return int(written), err
	}
	return int(written), nil
}

func (p *windowsSerialPort) Close() error {
	var err error
	p.closeOnce.Do(func() {
		p.closed.Store(true)
		// CancelIoEx wakes a pending overlapped Read/Write before the handle
		// goes away; closing a handle with I/O in flight is not a cancel.
		_ = windows.CancelIoEx(p.handle, nil)
		err = windows.CloseHandle(p.handle)
	})
	if err != nil && !errors.Is(err, windows.ERROR_INVALID_HANDLE) {
		return err
	}
	return nil
}

func open(device string, host model.HostConfig) (Port, error) {
	device = strings.TrimSpace(device)
	if device == "" {
		return nil, errors.New(i18n.L("请填写串口设备"))
	}
	device = strings.TrimSuffix(device, ":")
	if !strings.HasPrefix(strings.ToUpper(device), `\\.\`) {
		device = `\\.\` + strings.TrimPrefix(device, `\`)
	}
	path, err := windows.UTF16PtrFromString(device)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(
		path,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		0,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_OVERLAPPED,
		0,
	)
	if err != nil {
		switch err {
		case windows.ERROR_ACCESS_DENIED:
			return nil, errors.New(i18n.L("串口被占用或没有访问权限"))
		case windows.ERROR_FILE_NOT_FOUND:
			return nil, errors.New(i18n.L("串口不存在"))
		default:
			return nil, err
		}
	}
	if err := windows.SetupComm(handle, 4096, 4096); err != nil {
		_ = windows.CloseHandle(handle)
		return nil, err
	}

	var dcb windows.DCB
	dcb.DCBlength = uint32(unsafe.Sizeof(dcb))
	if err := windows.GetCommState(handle, &dcb); err != nil {
		_ = windows.CloseHandle(handle)
		return nil, err
	}
	configureWindowsSerialDCB(&dcb, host)
	if err := windows.SetCommState(handle, &dcb); err != nil {
		_ = windows.CloseHandle(handle)
		return nil, err
	}

	timeouts := windows.CommTimeouts{
		// A read returns as soon as one byte is available, with a bounded
		// 200 ms idle timeout. This keeps Close responsive without a busy loop.
		ReadIntervalTimeout:         0xFFFFFFFF,
		ReadTotalTimeoutMultiplier:  0xFFFFFFFF,
		ReadTotalTimeoutConstant:    200,
		WriteTotalTimeoutMultiplier: 0,
		WriteTotalTimeoutConstant:   0,
	}
	if err := windows.SetCommTimeouts(handle, &timeouts); err != nil {
		_ = windows.CloseHandle(handle)
		return nil, err
	}
	_ = windows.PurgeComm(handle, windows.PURGE_RXCLEAR|windows.PURGE_TXCLEAR)
	port := &windowsSerialPort{handle: handle}
	port.dtr.Store(dcb.Flags&dcbDtrControlMask == windows.DTR_CONTROL_ENABLE)
	port.rts.Store(dcb.Flags&dcbRtsControlMask == windows.RTS_CONTROL_ENABLE)
	return port, nil
}

func configureWindowsSerialDCB(dcb *windows.DCB, host model.HostConfig) {
	dcb.BaudRate = uint32(host.SerialBaud)
	if dcb.BaudRate == 0 {
		dcb.BaudRate = 115200
	}
	switch host.SerialDataBits {
	case 5, 6, 7:
		dcb.ByteSize = byte(host.SerialDataBits)
	default:
		dcb.ByteSize = 8
	}
	switch host.SerialParity {
	case model.SerialParityOdd:
		dcb.Parity = windows.ODDPARITY
	case model.SerialParityEven:
		dcb.Parity = windows.EVENPARITY
	default:
		dcb.Parity = windows.NOPARITY
	}
	if host.SerialStopBits == 2 {
		dcb.StopBits = windows.TWOSTOPBITS
	} else {
		dcb.StopBits = windows.ONESTOPBIT
	}

	flags := dcb.Flags
	flags &^= dcbParity | dcbOutxCtsFlow | dcbOutxDsrFlow | dcbDsrSensitivity |
		dcbOutX | dcbInX | dcbErrorChar | dcbNull | dcbAbortOnError |
		dcbRtsControlMask | dcbDtrControlMask
	flags |= dcbBinary
	if dcb.Parity != windows.NOPARITY {
		flags |= dcbParity
	}
	flags |= windows.DTR_CONTROL_ENABLE
	switch host.SerialFlow {
	case model.SerialFlowHardware:
		// RTS/CTS: the driver gates transmission on CTS and drives RTS itself.
		flags |= dcbOutxCtsFlow | windows.RTS_CONTROL_HANDSHAKE
	case model.SerialFlowSoftware:
		// XON/XOFF: both directions are handled by the serial driver.
		flags |= dcbOutX | dcbInX | windows.RTS_CONTROL_ENABLE
		dcb.XonLim = 2048
		dcb.XoffLim = 512
		dcb.XonChar = 0x11
		dcb.XoffChar = 0x13
	default:
		flags |= windows.RTS_CONTROL_ENABLE
	}
	dcb.Flags = flags
}

var _ Port = (*windowsSerialPort)(nil)

// Keep fmt referenced in platform builds where error wrapping is optimized out.

func serialWindowsDisconnected(err error) bool {
	return errors.Is(err, windows.ERROR_DEVICE_NOT_CONNECTED) ||
		errors.Is(err, windows.ERROR_IO_DEVICE) ||
		errors.Is(err, windows.ERROR_GEN_FAILURE) ||
		errors.Is(err, windows.ERROR_BAD_COMMAND)
}
