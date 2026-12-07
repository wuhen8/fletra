//go:build darwin

package term

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

// readSharedMemory uses the POSIX shm_open syscall directly; macOS has no
// /dev/shm directory to open by path.
func readSharedMemory(name string, size, offset int) ([]byte, error) {
	cname, err := syscall.BytePtrFromString(name)
	if err != nil {
		return nil, fmt.Errorf("invalid shared memory name")
	}
	fd, _, errno := syscall.Syscall(syscall.SYS_SHM_OPEN, uintptr(unsafe.Pointer(cname)), 0, 0)
	if errno != 0 {
		return nil, fmt.Errorf("cannot open shared memory")
	}
	f := os.NewFile(fd, name)
	defer f.Close()
	defer syscall.Syscall(syscall.SYS_SHM_UNLINK, uintptr(unsafe.Pointer(cname)), 0, 0)
	return readShmFile(f, size, offset)
}
