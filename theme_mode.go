package main

import (
	"strings"

	"github.com/egoist/mygo"
)

// App theme modes. They are stored as stable lowercase values so the
// config stays readable and does not depend on the current UI language.
const (
	appThemeSystem = "system"
	appThemeLight  = "light"
	appThemeDark   = "dark"
)

// normalizeThemeMode keeps old or hand-edited configs usable. An unset
// theme follows the desktop, matching the behavior before the preference
// existed.
func normalizeThemeMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case appThemeLight, "light-mode":
		return appThemeLight
	case appThemeDark, "dark-mode":
		return appThemeDark
	case appThemeSystem, "auto", "":
		return appThemeSystem
	default:
		return appThemeSystem
	}
}

func themeModeIndex(mode string) int {
	switch normalizeThemeMode(mode) {
	case appThemeLight:
		return 1
	case appThemeDark:
		return 2
	default:
		return 0
	}
}

func themeModeAt(index int) string {
	switch index {
	case 1:
		return appThemeLight
	case 2:
		return appThemeDark
	default:
		return appThemeSystem
	}
}

func themeModeLabel(mode string) string {
	switch normalizeThemeMode(mode) {
	case appThemeLight:
		return L("浅色")
	case appThemeDark:
		return L("深色")
	default:
		return L("跟随系统")
	}
}

func themeSourceFor(mode string) mygo.ThemeSource {
	switch normalizeThemeMode(mode) {
	case appThemeLight:
		return mygo.ThemeLight
	case appThemeDark:
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}

// applyThemeSource synchronizes the native window appearance with the app
// preference. Headless tests have no window, and their colors come from
// applyModernTheme's explicit mode instead.
func (d *desk) applyThemeSource() {
	if d == nil || d.win == nil {
		return
	}
	mygo.Theme.SetSource(themeSourceFor(d.settings.Theme))
}
