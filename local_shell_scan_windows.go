//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
)

const windowsCreateNoWindow = 0x08000000

func scanLocalShells() []localShellChoice {
	out := make([]localShellChoice, 0, 10)
	seenID := map[string]bool{}
	seenPath := map[string]bool{}
	add := func(id, path string, args []string) {
		if path == "" || seenID[id] {
			return
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			return
		}
		canonical := strings.ToLower(filepath.Clean(path))
		if seenPath[canonical] {
			return
		}
		seenID[id] = true
		seenPath[canonical] = true
		out = append(out, localShellChoice{ID: id, Path: path, Args: args})
	}

	cmd := localShellDefaultWindows()
	add("cmd", cmd, localShellStartArgs(cmd))

	systemRoot := strings.TrimSpace(os.Getenv("SystemRoot"))
	if systemRoot == "" {
		systemRoot = `C:\Windows`
	}
	powershell := filepath.Join(systemRoot, `System32\WindowsPowerShell\v1.0\powershell.exe`)
	add("powershell", powershell, localShellStartArgs(powershell))

	for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
		if root == "" {
			continue
		}
		add("pwsh", filepath.Join(root, "PowerShell", "7", "pwsh.exe"), localShellStartArgs("pwsh"))
		add("nu", filepath.Join(root, "nu", "bin", "nu.exe"), nil)
		add("git-bash", filepath.Join(root, "Git", "bin", "bash.exe"), localShellStartArgs("bash"))
	}
	for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA")} {
		if root == "" {
			continue
		}
		// Per-user Git installs put Git under LOCALAPPDATA\Programs\Git; the
		// other prefixes keep the system-wide layout.
		gitRoot := filepath.Join(root, "Git")
		if strings.EqualFold(root, os.Getenv("LOCALAPPDATA")) {
			gitRoot = filepath.Join(root, "Programs", "Git")
		}
		add("git-bash", filepath.Join(gitRoot, "bin", "bash.exe"), localShellStartArgs("bash"))
	}
	if path, err := exec.LookPath("pwsh.exe"); err == nil {
		add("pwsh", path, localShellStartArgs("pwsh"))
	}
	if path, err := exec.LookPath("nu.exe"); err == nil {
		add("nu", path, nil)
	}
	if path, err := exec.LookPath("git.exe"); err == nil {
		// Derive Git Bash from the real git.exe that PATH resolves, not from
		// any bash.exe: System32\bash.exe belongs to WSL and is not Git Bash.
		for _, candidate := range []string{
			filepath.Join(filepath.Dir(filepath.Dir(path)), "bin", "bash.exe"),
			filepath.Join(filepath.Dir(path), "bash.exe"),
		} {
			add("git-bash", candidate, localShellStartArgs("bash"))
		}
	}
	if path, err := exec.LookPath("bash.exe"); err == nil && strings.Contains(strings.ToLower(path), `\git\`) {
		add("git-bash", path, localShellStartArgs("bash"))
	}

	wsl := filepath.Join(systemRoot, `System32\wsl.exe`)
	if info, err := os.Stat(wsl); err == nil && !info.IsDir() {
		distros, defaultDistro := scanWSLDistros(wsl)
		if len(distros) == 0 {
			out = append(out, localShellChoice{ID: "wsl", Path: wsl, Args: []string{"--cd", "~"}})
		} else {
			for _, distro := range distros {
				out = append(out, localShellChoice{
					ID:      "wsl:" + distro,
					Path:    wsl,
					Args:    []string{"-d", distro, "--cd", "~"},
					Distro:  distro,
					Default: strings.EqualFold(distro, defaultDistro),
				})
			}
		}
	}
	return out
}

func scanWSLDistros(wsl string) (distros []string, defaultDistro string) {
	distros = parseWSLQuietList(runWSLList(wsl, "--list", "--quiet"))
	if len(distros) == 0 {
		return nil, ""
	}
	// The quiet list carries names; the verbose list is consulted only for
	// the leading '*' that marks the default distribution.
	defaultDistro = parseWSLDefaultDistro(runWSLList(wsl, "--list", "--verbose"))
	return distros, defaultDistro
}

func runWSLList(wsl string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, wsl, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windowsCreateNoWindow}
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	return decodeWSLOutput(output)
}

func decodeWSLOutput(output []byte) string {
	if !bytes.ContainsRune(output, 0) {
		return string(output)
	}
	units := make([]uint16, 0, len(output)/2)
	for i := 0; i+1 < len(output); i += 2 {
		units = append(units, binary.LittleEndian.Uint16(output[i:i+2]))
	}
	return string(utf16.Decode(units))
}
