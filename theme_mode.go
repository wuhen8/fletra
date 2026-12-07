package main

import (
	"github.com/egoist/mygo"
	"github.com/wuhen8/fletra/internal/theme"
)

const (
	appThemeSystem = theme.System
	appThemeLight  = theme.Light
	appThemeDark   = theme.Dark
)

func normalizeThemeMode(mode string) string       { return theme.NormalizeMode(mode) }
func themeModeIndex(mode string) int              { return theme.ModeIndex(mode) }
func themeModeAt(index int) string                { return theme.ModeAt(index) }
func themeModeLabel(mode string) string           { return theme.ModeLabel(mode) }
func themeSourceFor(mode string) mygo.ThemeSource { return theme.SourceFor(mode) }

// applyThemeSource synchronizes the native window appearance with the app
// preference. Headless tests have no window, and their colors come from
// applyModernTheme's explicit mode instead.
func (d *desk) applyThemeSource() {
	if d == nil || d.win == nil {
		return
	}
	mygo.Theme.SetSource(themeSourceFor(d.settings.Theme))
}
