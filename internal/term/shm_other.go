//go:build !linux && !darwin && !windows

package term

import "fmt"

func readSharedMemory(name string, size, offset int) ([]byte, error) {
	return nil, fmt.Errorf("shared memory media is unsupported on this platform")
}
