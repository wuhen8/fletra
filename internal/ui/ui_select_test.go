package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSettingsScrollbackDropdownStaysOpenAcrossRebuild(t *testing.T) {
	d := newTestDesk(t)
	tt := ui.NewTester(d.rootView, 1358, 1000)
	d.openSettings()
	frameT(d, tt)
	if !tt.HasText("回滚缓冲") {
		t.Fatalf("scrollback field missing: %v", tt.Texts())
	}
	if err := tt.Click("10,000"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("50,000") {
		t.Fatalf("dropdown did not stay open after press: %v", tt.Texts())
	}
	// A background rebuild (terminal title/output, timer, etc.) must not
	// collapse an open dropdown either.
	frameT(d, tt)
	if !tt.HasText("50,000") {
		t.Fatalf("dropdown collapsed after rebuild: %v", tt.Texts())
	}
	if err := tt.Click("50,000"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.settings.TerminalScrollback != 50000 {
		t.Fatalf("scrollback = %d, want 50000", d.settings.TerminalScrollback)
	}
	if tt.HasText("1,000") {
		t.Fatalf("dropdown still open after choosing: %v", tt.Texts())
	}
}

func TestSettingsScrollbackDropdownKeyboardOpenSurvivesRebuild(t *testing.T) {
	d := newTestDesk(t)
	tt := ui.NewTester(d.rootView, 1358, 1000)
	d.openSettings()
	frameT(d, tt)
	tt.ClickAt(ui.Point{})
	if _, ok := tt.Find("10,000"); !ok {
		t.Fatalf("scrollback select not found: %v", tt.Texts())
	}
	if err := tt.Focus("10,000"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("50,000") {
		t.Fatalf("dropdown did not open with keyboard: %v", tt.Texts())
	}
	frameT(d, tt)
	if !tt.HasText("50,000") {
		t.Fatalf("keyboard-opened dropdown collapsed after rebuild: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText("50,000") {
		t.Fatalf("dropdown still open after Escape: %v", tt.Texts())
	}
	if d.selectOpenSignal("settings.terminal.scrollback").Get() {
		t.Fatal("open signal still true after Escape")
	}
}
