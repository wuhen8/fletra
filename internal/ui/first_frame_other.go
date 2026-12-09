//go:build !linux

package ui

import "github.com/egoist/mygo"

// nudgeFirstFrame does nothing off Linux: the native backends of macOS and
// Windows present their first frame after the window is on screen.
func nudgeFirstFrame(*mygo.Window) {}
