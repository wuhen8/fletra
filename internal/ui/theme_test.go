package ui

import (
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/theme"
)

func TestNormalizeThemeMode(t *testing.T) {
	tests := map[string]string{
		"":        theme.System,
		"system":  theme.System,
		"auto":    theme.System,
		"light":   theme.Light,
		"LIGHT":   theme.Light,
		"dark":    theme.Dark,
		" dark ":  theme.Dark,
		"unknown": theme.System,
	}
	for in, want := range tests {
		if got := theme.NormalizeMode(in); got != want {
			t.Errorf("theme.NormalizeMode(%q) = %q, want %q", in, got, want)
		}
	}
	if theme.ModeAt(theme.ModeIndex(theme.Dark)) != theme.Dark {
		t.Fatal("dark mode did not survive the segmented index round-trip")
	}
}

func TestModernThemeFollowsPinnedMode(t *testing.T) {
	base := ui.Theme{Dark: false, FontSize: 13}
	light := modernTheme(base, false)
	if light.Dark || light.Background != s.Hex("#F1F2F4") || light.Accent != s.Hex("#6E5A83") {
		t.Fatalf("light palette = %+v", light)
	}
	dark := modernTheme(base, true)
	if !dark.Dark || dark.Background != s.Hex("#17161A") || dark.Accent != s.Hex("#C4A7E7") {
		t.Fatalf("dark palette = %+v", dark)
	}
}

func TestThemePreferencePersists(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.settings.Theme = theme.Dark
	if !d.saveSettings(true) {
		t.Fatalf("saveSettings failed: %s", d.settingsErr)
	}
	if got := d.app.Store.Settings().Theme; got != theme.Dark {
		t.Fatalf("stored theme = %q, want %q", got, theme.Dark)
	}
	d.settings.Theme = theme.Light
	if !d.saveSettings(true) {
		t.Fatalf("second saveSettings failed: %s", d.settingsErr)
	}
	if got := d.app.Store.Settings().Theme; got != theme.Light {
		t.Fatalf("stored theme = %q, want %q", got, theme.Light)
	}
}

func TestAppearanceSettingsSwitchTheme(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.openSettings()
	d.settingsTab = "appearance"
	tt := ui.NewTesterWith(d.rootView, 1200, 820, ui.TesterOptions{Dark: false})
	frameT(d, tt)
	if !tt.HasText("外观") || !tt.HasText("应用主题") {
		t.Fatalf("appearance settings did not render: %v", tt.Texts())
	}
	if !tt.HasText("跟随系统") || !tt.HasText("浅色") || !tt.HasText("深色") {
		t.Fatalf("theme choices missing: %v", tt.Texts())
	}
	if err := clickT(d, tt, "深色"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if d.settings.Theme != theme.Dark {
		t.Fatalf("settings theme = %q, want dark", d.settings.Theme)
	}
	if got := d.app.Store.Settings().Theme; got != theme.Dark {
		t.Fatalf("stored theme = %q, want dark", got)
	}
	assertDarkFrame(t, tt.Image(), true)

	if err := clickT(d, tt, "浅色"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if d.settings.Theme != theme.Light {
		t.Fatalf("settings theme = %q, want light", d.settings.Theme)
	}
	assertDarkFrame(t, tt.Image(), false)

	if err := clickT(d, tt, "跟随系统"); err != nil {
		t.Fatal(err)
	}
	frameT(d, tt)
	if d.settings.Theme != theme.System {
		t.Fatalf("settings theme = %q, want system", d.settings.Theme)
	}
	assertDarkFrame(t, tt.Image(), false)
	tt.SetDark(true)
	frameT(d, tt)
	// The view follows the new appearance as it is built again.
	frameT(d, tt)
	assertDarkFrame(t, tt.Image(), true)
}

func assertDarkFrame(t *testing.T, img interface{ At(int, int) color.Color }, wantDark bool) {
	t.Helper()
	c := img.At(3, 3)
	r, g, b, _ := c.RGBA()
	dark := r < 0x8000 && g < 0x8000 && b < 0x8000
	if dark != wantDark {
		t.Fatalf("frame corner = #%04x%04x%04x, want dark=%v", r, g, b, wantDark)
	}
}
