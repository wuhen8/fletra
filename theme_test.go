package main

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNormalizeThemeMode(t *testing.T) {
	tests := map[string]string{
		"":        appThemeSystem,
		"system":  appThemeSystem,
		"auto":    appThemeSystem,
		"light":   appThemeLight,
		"LIGHT":   appThemeLight,
		"dark":    appThemeDark,
		" dark ":  appThemeDark,
		"unknown": appThemeSystem,
	}
	for in, want := range tests {
		if got := normalizeThemeMode(in); got != want {
			t.Errorf("normalizeThemeMode(%q) = %q, want %q", in, got, want)
		}
	}
	if themeModeAt(themeModeIndex(appThemeDark)) != appThemeDark {
		t.Fatal("dark mode did not survive the segmented index round-trip")
	}
}

func TestModernThemeFollowsPinnedMode(t *testing.T) {
	base := ui.Theme{Dark: false, FontSize: 13}
	light := modernTheme(base, false)
	if light.Dark || light.Background != ui.Hex("#F1F2F4") || light.Accent != ui.Hex("#6E5A83") {
		t.Fatalf("light palette = %+v", light)
	}
	dark := modernTheme(base, true)
	if !dark.Dark || dark.Background != ui.Hex("#17161A") || dark.Accent != ui.Hex("#C4A7E7") {
		t.Fatalf("dark palette = %+v", dark)
	}
}

func TestThemePreferencePersists(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.settings.Theme = appThemeDark
	if !d.saveSettings(true) {
		t.Fatalf("saveSettings failed: %s", d.settingsErr)
	}
	if got := d.app.store.Settings().Theme; got != appThemeDark {
		t.Fatalf("stored theme = %q, want %q", got, appThemeDark)
	}
	d.settings.Theme = appThemeLight
	if !d.saveSettings(true) {
		t.Fatalf("second saveSettings failed: %s", d.settingsErr)
	}
	if got := d.app.store.Settings().Theme; got != appThemeLight {
		t.Fatalf("stored theme = %q, want %q", got, appThemeLight)
	}
}

func TestAppearanceSettingsSwitchTheme(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.openSettings()
	d.settingsTab = "appearance"
	tt := ui.NewTesterWith(d.view, 1200, 820, ui.TesterOptions{Dark: false})
	tt.Frame()
	if !tt.HasText("外观") || !tt.HasText("应用主题") {
		t.Fatalf("appearance settings did not render: %v", tt.Texts())
	}
	if !tt.HasText("跟随系统") || !tt.HasText("浅色") || !tt.HasText("深色") {
		t.Fatalf("theme choices missing: %v", tt.Texts())
	}
	if err := tt.Click("深色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.settings.Theme != appThemeDark {
		t.Fatalf("settings theme = %q, want dark", d.settings.Theme)
	}
	if got := d.app.store.Settings().Theme; got != appThemeDark {
		t.Fatalf("stored theme = %q, want dark", got)
	}
	assertDarkFrame(t, tt.Image(), true)

	if err := tt.Click("浅色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.settings.Theme != appThemeLight {
		t.Fatalf("settings theme = %q, want light", d.settings.Theme)
	}
	assertDarkFrame(t, tt.Image(), false)

	if err := tt.Click("跟随系统"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.settings.Theme != appThemeSystem {
		t.Fatalf("settings theme = %q, want system", d.settings.Theme)
	}
	assertDarkFrame(t, tt.Image(), false)
	tt.SetDark(true)
	tt.Frame()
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
