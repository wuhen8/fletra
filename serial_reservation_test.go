package main

import (
	"path/filepath"
	"testing"
)

func TestSerialPortReservation(t *testing.T) {
	device := filepath.Join(t.TempDir(), "tty-test")
	release, err := reserveSerialPort(device)
	if err != nil {
		t.Fatalf("first reservation: %v", err)
	}
	if _, err := reserveSerialPort(device); err == nil {
		t.Fatal("second reservation unexpectedly succeeded")
	}
	release()
	release() // idempotent: finish and Close can both run
	release2, err := reserveSerialPort(device)
	if err != nil {
		t.Fatalf("reservation after release: %v", err)
	}
	release2()
}
