//go:build linux

package localshell

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// unixProcessSnapshot reads the system process table without invoking a
// helper binary. Linux exposes the parent, process-group and session ids in
// /proc/<pid>/stat, which is exactly what terminal shutdown needs.
func unixProcessSnapshot() []unixProcessEntry {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	out := make([]unixProcessEntry, 0, len(entries))
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		data, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "stat"))
		if err != nil {
			continue
		}
		if item, ok := parseLinuxProcStat(data); ok {
			out = append(out, item)
		}
	}
	return out
}

// parseLinuxProcStat parses the fields after the command name. The command
// name itself is enclosed in parentheses and may contain spaces or another
// closing parenthesis, so split on the final ") " rather than whitespace.
func parseLinuxProcStat(data []byte) (unixProcessEntry, bool) {
	firstSpace := bytes.IndexByte(data, ' ')
	commandEnd := bytes.LastIndex(data, []byte(") "))
	if firstSpace <= 0 || commandEnd < firstSpace {
		return unixProcessEntry{}, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data[:firstSpace])))
	if err != nil || pid <= 0 {
		return unixProcessEntry{}, false
	}
	fields := strings.Fields(string(data[commandEnd+2:]))
	if len(fields) < 4 {
		return unixProcessEntry{}, false
	}
	ppid, err1 := strconv.Atoi(fields[1])
	pgid, err2 := strconv.Atoi(fields[2])
	if err1 != nil || err2 != nil {
		return unixProcessEntry{}, false
	}
	return unixProcessEntry{
		pid:    pid,
		ppid:   ppid,
		pgid:   pgid,
		zombie: fields[0] == "Z",
	}, true
}
