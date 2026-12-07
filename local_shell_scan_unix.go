//go:build linux || darwin

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// knownUnixShells keeps the scan focused on interactive shells. /etc/shells
// can contain helpers such as tmux, which are not useful as a login command
// for a terminal tab.
var knownUnixShells = map[string]bool{
	"zsh": true, "bash": true, "fish": true, "nu": true,
	"sh": true, "dash": true, "ksh": true, "ksh93": true,
	"mksh": true, "yash": true, "tcsh": true, "csh": true,
}

func scanLocalShells() []localShellChoice {
	seen := map[string]bool{}
	out := make([]localShellChoice, 0, 8)
	add := func(path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() || info.Mode()&0111 == 0 {
			return
		}
		base := strings.ToLower(strings.TrimSuffix(filepath.Base(path), ".exe"))
		if !knownUnixShells[base] || seen[base] {
			return
		}
		seen[base] = true
		out = append(out, localShellChoice{
			ID:   base,
			Path: path,
			Args: localShellStartArgs(path),
		})
	}

	if data, err := os.ReadFile("/etc/shells"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			add(line)
		}
	}

	for _, name := range []string{"zsh", "bash", "fish", "nu", "sh", "dash", "ksh", "tcsh"} {
		if path, err := exec.LookPath(name); err == nil {
			add(path)
		}
	}
	// A GUI launch can have a sparse PATH; these are the usual Homebrew and
	// local install prefixes when /etc/shells has not been updated yet.
	for _, dir := range []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin"} {
		for _, name := range []string{"zsh", "bash", "fish", "nu", "sh", "dash", "ksh", "tcsh"} {
			add(filepath.Join(dir, name))
		}
	}
	return out
}
