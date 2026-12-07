//go:build windows

package term

import (
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// readSharedMemory opens a named file mapping on Windows. Kitty's S key is
// required here: MapViewOfFile cannot discover the object size safely, so an
// unspecified size is rejected instead of reading past the mapping.
func readSharedMemory(name string, size, offset int) ([]byte, error) {
	if size <= 0 || size > maxImageBytes || offset < 0 {
		return nil, fmt.Errorf("shared memory size is required")
	}
	n, err := windows.UTF16PtrFromString(strings.TrimPrefix(name, "/"))
	if err != nil {
		return nil, fmt.Errorf("invalid shared memory name")
	}
	h, err := windows.CreateFileMapping(windows.InvalidHandle, nil, windows.PAGE_READONLY, 0, 0, n)
	if err != nil {
		return nil, fmt.Errorf("cannot open shared memory")
	}
	defer windows.CloseHandle(h)
	addr, err := windows.MapViewOfFile(h, windows.FILE_MAP_READ, 0, 0, 0)
	if err != nil {
		return nil, fmt.Errorf("cannot map shared memory")
	}
	defer windows.UnmapViewOfFile(addr)
	all := unsafe.Slice((*byte)(unsafe.Pointer(addr)), int(size)+offset)
	raw := append([]byte(nil), all[offset:]...)
	return raw, nil
}
