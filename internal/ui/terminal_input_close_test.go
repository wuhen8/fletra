package ui

import "testing"

func TestTermStateCloseIsIdempotent(t *testing.T) {
	ts := newTermState()
	ts.close()
	ts.close()
	if err := ts.pushInput([]byte("x")); err != nil {
		t.Fatalf("push after close: %v", err)
	}
	if _, err := ts.emu.Read(make([]byte, 8)); err == nil {
		t.Fatal("emulator still open after terminal close")
	}
}
