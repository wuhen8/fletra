package main

import "testing"

func TestNormalizeTerminalSettingsFillsDefaults(t *testing.T) {
	var s Settings
	if !normalizeTerminalSettings(&s) {
		t.Fatal("zero settings should be normalized")
	}
	if s.TerminalFontFamily != "monospace" || s.TerminalFontSize != 13 ||
		s.TerminalLineHeight != 1.22 || s.TerminalTheme != "default" ||
		s.TerminalCursorStyle != "block" || s.TerminalScrollback != 10000 {
		t.Fatalf("unexpected defaults: %+v", s)
	}
}

func TestNormalizeTerminalSettingsSnapsValues(t *testing.T) {
	s := Settings{
		TerminalFontFamily:  "  ",
		TerminalFontSize:    17,
		TerminalLineHeight:  1.3,
		TerminalPadding:     6,
		TerminalTheme:       "Dracula",
		TerminalCursorStyle: "beam",
		TerminalScrollback:  12000,
	}
	if !normalizeTerminalSettings(&s) {
		t.Fatal("settings should be normalized")
	}
	if s.TerminalFontFamily != "monospace" || s.TerminalFontSize != 16 ||
		s.TerminalLineHeight != 1.3 || s.TerminalPadding != 4 ||
		s.TerminalTheme != "dracula" || s.TerminalCursorStyle != "block" ||
		s.TerminalScrollback != 10000 {
		t.Fatalf("unexpected normalized settings: %+v", s)
	}
}
