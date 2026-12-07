package main

import (
	"image/png"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

func writeThemeShot(t *testing.T, path string, v func(*ui.Context), w, h int, systemDark bool) {
	t.Helper()
	tt := ui.NewTesterWith(v, w, h, ui.TesterOptions{Dark: systemDark})
	tt.Frame()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestThemeAppearanceShots(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.openSettings()
	d.settingsTab = "appearance"

	d.settings.Theme = appThemeLight
	writeThemeShot(t, "/tmp/theme-settings-light.png", d.view, 1200, 820, true)
	d.settings.Theme = appThemeDark
	writeThemeShot(t, "/tmp/theme-settings-dark.png", d.view, 1200, 820, false)
	d.settings.Theme = appThemeSystem
	writeThemeShot(t, "/tmp/theme-settings-system-dark.png", d.view, 1200, 820, true)

	d.goOverview()
	d.settings.Theme = appThemeDark
	writeThemeShot(t, "/tmp/theme-overview-dark.png", d.view, 1358, 855, false)
	d.settings.Theme = appThemeLight
	writeThemeShot(t, "/tmp/theme-overview-light.png", d.view, 1358, 855, true)
}
