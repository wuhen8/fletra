package ui

import (
	"image/png"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/theme"
)

func writeThemeShot(t *testing.T, path string, v func(), w, h int, systemDark bool) {
	t.Helper()
	tt := ui.NewTesterWith(v, float32(w), float32(h), ui.TesterOptions{Dark: systemDark})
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

	d.settings.Theme = theme.Light
	writeThemeShot(t, "/tmp/theme-settings-light.png", d.view, 1200, 820, true)
	d.settings.Theme = theme.Dark
	writeThemeShot(t, "/tmp/theme-settings-dark.png", d.view, 1200, 820, false)
	d.settings.Theme = theme.System
	writeThemeShot(t, "/tmp/theme-settings-system-dark.png", d.view, 1200, 820, true)

	d.goOverview()
	d.settings.Theme = theme.Dark
	writeThemeShot(t, "/tmp/theme-overview-dark.png", d.view, 1358, 855, false)
	d.settings.Theme = theme.Light
	writeThemeShot(t, "/tmp/theme-overview-light.png", d.view, 1358, 855, true)
}
