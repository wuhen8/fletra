package main

import (
	"github.com/egoist/mygo"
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
		t.Background = ui.Hex("#17161A")
		t.Surface = ui.Hex("#211F25")
		t.SurfaceHover = ui.Hex("#2C2931")
		t.SurfacePressed = ui.Hex("#38343D")
		t.Border = ui.Hex("#3A3640")
		t.Text = ui.Hex("#F2EFF5")
		t.TextMuted = ui.Hex("#A49EAC")
		t.Accent = ui.Hex("#C4A7E7")
		t.AccentHover = ui.Hex("#D2BCF0")
		t.AccentPressed = ui.Hex("#B18EDC")
		t.AccentText = ui.Hex("#1D1424")
		t.Danger = ui.Hex("#E06A63")
		t.Warning = ui.Hex("#DFAE55")
		t.Success = ui.Hex("#7FB081")
		t.Selection = ui.RGBA(196, 167, 231, 0.24)
		t.Focus = ui.RGBA(196, 167, 231, 0.52)
		t.Scrollbar = ui.RGBA(245, 240, 255, 0.20)
	} else {
		t.Background = ui.Hex("#F1F2F4")
		t.Surface = ui.Hex("#FCFCFD")
		t.SurfaceHover = ui.Hex("#F1EFF4")
		t.SurfacePressed = ui.Hex("#E7E4EC")
		t.Border = ui.Hex("#DEDDE3")
		t.Text = ui.Hex("#1D1C21")
		t.TextMuted = ui.Hex("#75727D")
		t.Accent = ui.Hex("#6E5A83")
		t.AccentHover = ui.Hex("#5E4C71")
		t.AccentPressed = ui.Hex("#4E3E5E")
		t.AccentText = ui.Hex("#FFFFFF")
		t.Danger = ui.Hex("#B84747")
		t.Warning = ui.Hex("#A97A1F")
		t.Success = ui.Hex("#4E7A52")
		t.Selection = ui.RGBA(110, 90, 131, 0.18)
		t.Focus = ui.RGBA(110, 90, 131, 0.48)
		t.Scrollbar = ui.RGBA(35, 32, 40, 0.16)
	}
	t.Radius = 10
	return t
}

// applyModernTheme resolves the app's theme mode against the system base and
// installs the resulting palette for this frame. A pinned mode wins over the
// desktop appearance; system mode keeps following c.Theme().
func applyModernTheme(c *ui.Context, mode string) {
	base := c.Theme()
	dark := base.Dark
	switch theme.NormalizeMode(mode) {
	case theme.Light:
		dark = false
	case theme.Dark:
		dark = true
	}
	t := modernTheme(*base, dark)
	// Keep the system's text scale/contrast preferences without replacing
	// the app's own background, surface and accent palette.
	prefs := c.Preferences()
	prefs.Accent = ui.Transparent
	if prefs.TextScale > 0 {
		t.FontSize = base.FontSize * prefs.TextScale
	}
	c.SetTheme(&t)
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
