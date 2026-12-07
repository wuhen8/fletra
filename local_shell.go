package main

import (
	"time"

	"github.com/wuhen8/fletra/internal/localshell"
)

// Compatibility layer for the local shell package. The implementation and
// platform-specific process handling live in internal/localshell.

type LocalShell = localshell.LocalShell

type localShellChoice = localshell.Choice

func LocalShellPath() string { return localshell.LocalShellPath() }

func LocalShellPathFor(preferred string) string { return localshell.LocalShellPathFor(preferred) }

func LocalShellSpecFor(preferred string) localShellChoice {
	return localshell.LocalShellSpecFor(preferred)
}

func localShellChoices() []localShellChoice { return localshell.Choices() }

func localShellChoiceLabel(choice localShellChoice) string {
	return localshell.ChoiceLabel(choice)
}

func warmLocalShellChoices() { localshell.WarmChoices() }

func StartLocalShell(path string, cols, rows int, extraEnv ...string) (*LocalShell, error) {
	return localshell.StartLocalShell(path, cols, rows, extraEnv...)
}

func StartLocalShellSpec(spec localShellChoice, cols, rows int, extraEnv ...string) (*LocalShell, error) {
	return localshell.StartLocalShellSpec(spec, cols, rows, extraEnv...)
}

func startLocalShellWithArgs(path string, args []string, cols, rows int, extraEnv ...string) (*LocalShell, error) {
	return localshell.StartWithArgs(path, args, cols, rows, extraEnv...)
}

func waitLocalShells(deadline time.Time) { localshell.WaitLocalShells(deadline) }

func normalizeLocalShellEnv(env []string, shell string) []string {
	return localshell.NormalizeEnv(env, shell)
}
