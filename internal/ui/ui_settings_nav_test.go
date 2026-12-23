package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSettingsNavNativeListKeepsPage(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.openSettings()
	tt := ui.NewTester(d.rootView, 1358, 900)
	frameT(d, tt)
	if d.settingsTab != "terminal" {
		t.Fatalf("default settings tab = %q, want terminal", d.settingsTab)
	}
	nav, ok := tt.Find("外观")
	if !ok {
		t.Fatal("settings navigation item not shown")
	}
	pageVer := d.pageVer.Peek()
	contentVer := d.settingsContentVer.Peek()
	tt.ClickCount(nav.Center(), 1)
	tt.Frame()
	if d.settingsTab != "appearance" {
		t.Fatalf("settings tab = %q, want appearance", d.settingsTab)
	}
	if got := d.settingsNavSignal().Peek(); got != "appearance" {
		t.Fatalf("settings selection = %q, want appearance", got)
	}
	if got := d.pageVer.Peek(); got != pageVer {
		t.Fatalf("settings tab switch rebuilt the page: version %d -> %d", pageVer, got)
	}
	if got := d.settingsContentVer.Peek(); got <= contentVer {
		t.Fatalf("settings content did not refresh: version %d -> %d", contentVer, got)
	}
	if !d.settingsNavEl.Valid() {
		t.Fatal("settings navigation list was unmounted by the tab switch")
	}
	if !tt.HasText("应用主题") {
		t.Fatalf("appearance settings content did not render: %v", tt.Texts())
	}
}
