//go:build linux

package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"

	"github.com/wuhen8/fletra/internal/core"
	"github.com/wuhen8/fletra/internal/serialport"
)

func TestSerialPortConfigurationAndRawIO(t *testing.T) {
	ptmx, tty, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer ptmx.Close()
	name := tty.Name()
	_ = tty.Close()

	f, err := serialport.Open(name, HostConfig{
		SerialBaud: 115200, SerialDataBits: 8, SerialStopBits: 1,
		SerialParity: SerialParityNone, SerialFlow: SerialFlowNone,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	tm, err := serialport.GetTermios(int(f.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	if tm.Cflag&unix.CSIZE != unix.CS8 {
		t.Fatalf("data bits are not CS8: Cflag=%#x", tm.Cflag)
	}
	if tm.Cflag&unix.CSTOPB != 0 {
		t.Fatalf("stop bits unexpectedly 2: Cflag=%#x", tm.Cflag)
	}
	if tm.Cflag&unix.PARENB != 0 {
		t.Fatalf("parity unexpectedly enabled: Cflag=%#x", tm.Cflag)
	}
	if tm.Lflag&unix.ICANON != 0 {
		t.Fatalf("canonical mode still enabled: Lflag=%#x", tm.Lflag)
	}
	if tm.Cc[unix.VMIN] != 1 || tm.Cc[unix.VTIME] != 0 {
		t.Fatalf("VMIN/VTIME = %d/%d", tm.Cc[unix.VMIN], tm.Cc[unix.VTIME])
	}
	if _, err := ptmx.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	_ = f.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 16)
	n, err := f.Read(buf)
	if err != nil {
		t.Fatalf("serial read: %v", err)
	}
	if got := strings.TrimSpace(string(buf[:n])); got != "ping" {
		t.Fatalf("serial read = %q", got)
	}
}

func TestSerialTerminalRoundTrip(t *testing.T) {
	ptmx, tty, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer ptmx.Close()
	device := tty.Name()
	_ = tty.Close()

	d := newTestDesk(t)
	defer d.app.Close()
	h := core.NewHub(d.app.Store)
	defer h.DisconnectAll()
	host := saveTestHost(t, d, HostInput{
		Name: "serial", Protocol: ProtocolSerial, SerialPort: device,
		SerialBaud: 115200, SerialDataBits: 8, SerialStopBits: 1,
		SerialParity: SerialParityNone, SerialFlow: SerialFlowNone,
	})
	info, err := h.OpenTerminal(context.Background(), host.ID, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	term, err := h.Terminal(info.ShellID)
	if err != nil {
		t.Fatal(err)
	}
	output := make(chan string, 2)
	term.AttachOutput(func(data []byte) { output <- string(data) })
	closed := make(chan string, 1)
	term.SetClosed(func(reason string) { closed <- reason })

	if _, err := ptmx.Write([]byte("boot ok\n")); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-output:
		if !strings.Contains(got, "boot ok") {
			t.Fatalf("serial output = %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for serial output")
	}
	if err := term.Write([]byte("ping\n")); err != nil {
		t.Fatal(err)
	}
	_ = ptmx.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 16)
	n, err := ptmx.Read(buf)
	if err != nil {
		t.Fatalf("master read: %v", err)
	}
	if got := strings.TrimSpace(string(buf[:n])); got != "ping" {
		t.Fatalf("serial input = %q", got)
	}
	term.Close()
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("serial close callback did not run")
	}
}
