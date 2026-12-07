package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// localShellChoice is the resolved command for a locally installed shell.
// Args are kept with the choice because WSL distributions and Git Bash need
// their own startup arguments; looking only at the executable path loses that
// context.
type localShellChoice struct {
	ID      string
	Path    string
	Args    []string
	Distro  string
	Default bool
}

var (
	localShellChoicesOnce    sync.Once
	localShellChoicesScanned []localShellChoice
)

// localShellChoices is scanned once per process. The system-default entry is
// rebuilt on every call because tests and GUI launches can change $SHELL; only
// the installed-shell scan is cached. The settings page renders on every
// frame, so discovery must not spawn `where`, `ps` or `wsl` each time. A newly
// installed shell appears after the next app start.
func localShellChoices() []localShellChoice {
	localShellChoicesOnce.Do(func() {
		localShellChoicesScanned = scanLocalShells()
	})
	path := LocalShellPath()
	out := make([]localShellChoice, 0, len(localShellChoicesScanned)+1)
	out = append(out, localShellChoice{
		ID:   "",
		Path: path,
		Args: localShellStartArgs(path),
	})
	out = append(out, localShellChoicesScanned...)
	return out
}

func warmLocalShellChoices() {
	_ = localShellChoices()
}

func LocalShellSpecFor(preferred string) localShellChoice {
	preferred = strings.TrimSpace(preferred)
	choices := localShellChoices()
	if preferred != "" {
		for _, choice := range choices {
			if strings.EqualFold(choice.ID, preferred) {
				return choice
			}
		}
		// Preserve the old Windows preference values ("bash", "sh", "zsh")
		// that predate the Git Bash/WSL choices.
		if runtime.GOOS == "windows" {
			switch strings.ToLower(preferred) {
			case "bash", "sh", "zsh":
				if path, err := exec.LookPath(preferred + ".exe"); err == nil {
					return localShellChoice{ID: preferred, Path: path, Args: localShellStartArgs(path)}
				}
			}
		}
	}
	return choices[0]
}

func localShellChoiceLabel(choice localShellChoice) string {
	switch choice.ID {
	case "":
		return L("系统默认")
	case "cmd":
		return "Command Prompt"
	case "powershell":
		return "Windows PowerShell"
	case "pwsh":
		return "PowerShell 7"
	case "git-bash":
		return "Git Bash"
	case "nu":
		return "Nushell"
	case "wsl":
		return L("WSL（默认）")
	}
	if choice.Distro != "" {
		if choice.Default {
			return fmt.Sprintf(L("WSL：%s（默认）"), choice.Distro)
		}
		return "WSL: " + choice.Distro
	}
	base := strings.TrimSuffix(filepath.Base(choice.Path), ".exe")
	if base == "" || base == "." {
		return L("系统默认")
	}
	if strings.EqualFold(base, "nu") {
		return "Nushell"
	}
	return base
}
