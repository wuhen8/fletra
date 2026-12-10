package ui

import (
	"fmt"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/theme"
)

// modernTheme gives the app a graphite-and-iris palette: a cool graphite
// workspace, clean white content cards and a restrained plum accent,
// instead of the usual blue-on-white dashboard look. The system base theme
// still supplies typography and accessibility preferences; only the app
// palette follows the chosen light/dark mode.
func modernTheme(base ui.Theme, dark bool) ui.Theme {
	t := base
	t.Dark = dark
	if dark {
		t.Background = s.Hex("#17161A")
		t.Surface = s.Hex("#211F25")
		t.SurfaceHover = s.Hex("#2C2931")
		t.SurfacePressed = s.Hex("#38343D")
		t.Border = s.Hex("#3A3640")
		t.Text = s.Hex("#F2EFF5")
		t.TextMuted = s.Hex("#A49EAC")
		t.Accent = s.Hex("#C4A7E7")
		t.AccentHover = s.Hex("#D2BCF0")
		t.AccentPressed = s.Hex("#B18EDC")
		t.AccentText = s.Hex("#1D1424")
		t.Danger = s.Hex("#E06A63")
		t.Warning = s.Hex("#DFAE55")
		t.Success = s.Hex("#7FB081")
		t.Selection = s.RGBA(196, 167, 231, 0.24)
		t.Focus = s.RGBA(196, 167, 231, 0.52)
		t.Scrollbar = s.RGBA(245, 240, 255, 0.20)
	} else {
		t.Background = s.Hex("#F1F2F4")
		t.Surface = s.Hex("#FCFCFD")
		t.SurfaceHover = s.Hex("#F1EFF4")
		t.SurfacePressed = s.Hex("#E7E4EC")
		t.Border = s.Hex("#DEDDE3")
		t.Text = s.Hex("#1D1C21")
		t.TextMuted = s.Hex("#75727D")
		t.Accent = s.Hex("#6E5A83")
		t.AccentHover = s.Hex("#5E4C71")
		t.AccentPressed = s.Hex("#4E3E5E")
		t.AccentText = s.Hex("#FFFFFF")
		t.Danger = s.Hex("#B84747")
		t.Warning = s.Hex("#A97A1F")
		t.Success = s.Hex("#4E7A52")
		t.Selection = s.RGBA(110, 90, 131, 0.18)
		t.Focus = s.RGBA(110, 90, 131, 0.48)
		t.Scrollbar = s.RGBA(35, 32, 40, 0.16)
	}
	t.Radius = 10
	return t
}

// applyModernTheme resolves the app's theme mode against the system base and
// installs the resulting palette. A pinned mode wins over the desktop
// appearance; system mode keeps following c.Theme().
//
// SetThemes starts a native theme transition, so calling it from every view
// build makes MyGo rebuild the window, which builds the view again: an
// endless transition that freezes the main thread. applied is the key this
// window last installed; it is updated before SetThemes, because MyGo can
// rebuild the view synchronously from inside SetThemes and would otherwise
// re-enter with the old key.
func applyModernTheme(mode string, applied *string) {
	c := ui.Current()
	base := c.Theme()
	mode = theme.NormalizeMode(mode)
	prefs := c.Preferences()
	prefs.Accent = s.Transparent
	key := mode + "|" + fmt.Sprint(prefs.TextScale, prefs.HighContrast, prefs.ReduceTransparency, prefs.ReduceMotion)
	if applied != nil {
		if key == *applied {
			return
		}
		*applied = key
	}

	light := modernTheme(*base, false)
	dark := modernTheme(*base, true)
	// Keep the system's text scale without replacing the app's palette.
	if prefs.TextScale > 0 {
		light.FontSize = base.FontSize * prefs.TextScale
		dark.FontSize = base.FontSize * prefs.TextScale
	}
	switch mode {
	case theme.Light:
		c.SetTheme(&light)
	case theme.Dark:
		c.SetTheme(&dark)
	default:
		// SetThemes hands the window both palettes and lets the desktop
		// appearance pick: the palette follows the system, not a single
		// frozen choice.
		c.SetThemes(&light, &dark)
	}
}

// applyThemeSource synchronizes the native window appearance with the app
// preference. Headless tests have no window, and their colors come from
// applyModernTheme's explicit mode instead.
func (d *desk) applyThemeSource() {
	if d == nil || d.win == nil {
		return
	}
	mygo.Theme.SetSource(theme.SourceFor(d.settings.Theme))
}
