//go:build darwin

package localshell

import (
	"os/exec"
	"strconv"
	"strings"
)

// unixProcessSnapshot asks ps for the fields terminal shutdown needs. macOS
// has no /proc, and ps is the portable source for parent/group/session ids.
func unixProcessSnapshot() []unixProcessEntry {
	out, err := exec.Command("ps", "-axo", "pid=,ppid=,pgid=,stat=").Output()
	if err != nil {
		return nil
	}
	return parseDarwinProcessSnapshot(string(out))
}

func parseDarwinProcessSnapshot(output string) []unixProcessEntry {
	out := make([]unixProcessEntry, 0, 128)
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		pgid, err3 := strconv.Atoi(fields[2])
		if err1 != nil || err2 != nil || err3 != nil || pid <= 0 {
			continue
		}
		out = append(out, unixProcessEntry{
			pid:    pid,
			ppid:   ppid,
			pgid:   pgid,
			zombie: strings.Contains(fields[3], "Z"),
		})
	}
	return out
}
