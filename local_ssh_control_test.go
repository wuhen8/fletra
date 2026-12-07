package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalSSHControlPathStaysShort(t *testing.T) {
	c, err := newLocalSSHControl()
	if err != nil {
		t.Skipf("ssh not available: %v", err)
	}
	defer c.Cleanup()

	if fi, err := os.Stat("/tmp"); err == nil && fi.IsDir() && !strings.HasPrefix(c.Dir, "/tmp/") {
		t.Fatalf("control dir %q is not under the short /tmp root", c.Dir)
	}
	// OpenSSH refuses a socket path of 104 bytes or more. %C expands to a
	// 40-byte hash, and the path must keep a wide margin for that.
	socket := filepath.Join(c.Dir, strings.Repeat("a", 40))
	if len(socket) >= 90 {
		t.Fatalf("control socket path is %d bytes: %q", len(socket), socket)
	}
	if !strings.Contains(c.Env()[2], c.BinDir) {
		t.Fatalf("wrapper bin does not point at the control directory: %v", c.Env())
	}
	c.Cleanup()
	if _, err := os.Stat(c.Dir); !os.IsNotExist(err) {
		t.Fatalf("cleanup left %q behind: %v", c.Dir, err)
	}
}
