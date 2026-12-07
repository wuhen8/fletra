//go:build linux || darwin

package main

import (
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// serialPortCandidates lists likely USB/UART devices without opening them.
func serialPortCandidates() []string {
	var patterns []string
	if runtime.GOOS == "darwin" {
		patterns = []string{"/dev/cu.*"}
	} else {
		patterns = []string{"/dev/ttyUSB*", "/dev/ttyACM*", "/dev/ttyS*"}
	}
	seen := map[string]bool{}
	var out []string
	for _, pattern := range patterns {
		paths, _ := filepath.Glob(pattern)
		for _, path := range paths {
			if seen[path] || strings.Contains(path, "Bluetooth") {
				continue
			}
			seen[path] = true
			out = append(out, path)
		}
	}
	sort.Strings(out)
	return out
}
