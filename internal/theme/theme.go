package theme

import (
	"strings"

	"github.com/egoist/mygo"

	"github.com/wuhen8/fletra/internal/i18n"
)

// App theme modes. They are stored as stable lowercase values so the
// config stays readable and does not depend on the current UI language.
const (
	System = "system"
	Light  = "light"
	Dark   = "dark"
)

// NormalizeMode keeps old or hand-edited configs usable. An unset
// theme follows the desktop, matching the behavior before the preference
// existed.
func NormalizeMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case Light, "light-mode":
		return Light
	case Dark, "dark-mode":
		return Dark
	case System, "auto", "":
		return System
	default:
		return System
	}
}

func ModeIndex(mode string) int {
	switch NormalizeMode(mode) {
	case Light:
		return 1
	case Dark:
		return 2
	default:
		return 0
	}
}

func ModeAt(index int) string {
	switch index {
	case 1:
		return Light
	case 2:
		return Dark
	default:
		return System
	}
}

func ModeLabel(mode string) string {
	switch NormalizeMode(mode) {
	case Light:
		return i18n.L("浅色")
	case Dark:
		return i18n.L("深色")
	default:
		return i18n.L("跟随系统")
	}
}

func SourceFor(mode string) mygo.ThemeSource {
	switch NormalizeMode(mode) {
	case Light:
		return mygo.ThemeLight
	case Dark:
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}
