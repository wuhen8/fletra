package main

import (
	"bytes"
	"github.com/wuhen8/fletra/internal/serialport"
	"testing"
	"time"
)

type shortSerialPort struct {
	chunks [][]byte
	limit  int
}

func (p *shortSerialPort) Read([]byte) (int, error) { return 0, nil }
func (p *shortSerialPort) Write(buf []byte) (int, error) {
	n := len(buf)
	if p.limit > 0 && n > p.limit {
		n = p.limit
	}
	p.chunks = append(p.chunks, append([]byte(nil), buf[:n]...))
	return n, nil
}
func (p *shortSerialPort) Close() error                    { return nil }
func (p *shortSerialPort) SetReadDeadline(time.Time) error { return nil }
func (p *shortSerialPort) Fd() uintptr                     { return 0 }
func (p *shortSerialPort) ControlState() (bool, bool)      { return true, true }
func (p *shortSerialPort) SetControlLine(serialport.ControlLine, bool) error {
	return nil
}
func (p *shortSerialPort) SendBreak(time.Duration) error { return nil }

func TestSerialShellWriteHandlesShortWrites(t *testing.T) {
	port := &shortSerialPort{limit: 3}
	s := &SerialShell{port: port}
	payload := []byte("AT+CGMR\r\nhello serial")
	if err := s.Write(payload); err != nil {
		t.Fatal(err)
	}
	if got := bytes.Join(port.chunks, nil); !bytes.Equal(got, payload) {
		t.Fatalf("serial write = %q, want %q", got, payload)
	}
	if len(port.chunks) < 3 {
		t.Fatalf("expected multiple short writes, got %d", len(port.chunks))
	}
}
