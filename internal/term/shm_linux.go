//go:build linux

package term

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// readSharedMemory reads a POSIX shm object on Linux. shm_open names appear
// under /dev/shm, so the filesystem view is the same object clients create.
func readSharedMemory(name string, size, offset int) ([]byte, error) {
	clean := filepath.Clean(name)
	path := clean
	if !strings.HasPrefix(path, "/dev/shm/") {
		path = filepath.Join("/dev/shm", strings.TrimPrefix(clean, "/"))
	}
	if !strings.HasPrefix(path, "/dev/shm/") {
		return nil, fmt.Errorf("invalid shared memory name")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot open shared memory")
	}
	defer f.Close()
	raw, err := readShmFile(f, size, offset)
	if err != nil {
		return nil, err
	}
	_ = os.Remove(path)
	return raw, nil
}
