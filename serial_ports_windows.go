//go:build windows

package main

import (
	"sort"
	"strconv"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// serialPortCandidates reads the Windows serial map. Unlike probing COM
// handles (which would briefly open every device and could disturb a modem),
// this is a passive registry lookup.
func serialPortCandidates() []string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DEVICEMAP\SERIALCOMM`, registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer key.Close()
	names, err := key.ReadValueNames(-1)
	if err != nil {
		return nil
	}
	seen := make(map[string]bool, len(names))
	ports := make([]string, 0, len(names))
	for _, name := range names {
		value, _, err := key.GetStringValue(name)
		if err != nil {
			continue
		}
		port := strings.ToUpper(strings.TrimSpace(value))
		if port == "" || seen[port] {
			continue
		}
		seen[port] = true
		ports = append(ports, port)
	}
	sort.Slice(ports, func(i, j int) bool {
		ni, nj := comPortNumber(ports[i]), comPortNumber(ports[j])
		if ni != nj {
			return ni < nj
		}
		return ports[i] < ports[j]
	})
	return ports
}

func comPortNumber(port string) int {
	number := strings.TrimPrefix(strings.ToUpper(port), "COM")
	n, err := strconv.Atoi(number)
	if err != nil {
		return 1 << 30
	}
	return n
}
