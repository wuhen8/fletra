package ui

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
)

// terminalAppearance is the small, render-only snapshot of the terminal
// preferences. It is read on the UI thread while painting, so changing the
// settings takes effect immediately without rebuilding a session.
type terminalAppearance struct {
	font        string
	size        float32
	lineHeight  float32
	padding     float32
	bg          s.Color
	fg          s.Color
	cursor      s.Color
	selection   s.Color
	cursorStyle string
}

type terminalTheme struct {
	bg, fg, cursor, selection s.Color
}

var terminalThemes = map[string]terminalTheme{
	"default": {
		bg:        s.RGB(9, 12, 17),
		fg:        s.RGB(216, 225, 234),
		cursor:    s.RGB(88, 166, 255),
		selection: s.RGB(38, 79, 120),
	},
	"light": {
		bg:        s.Hex("#F6F8FA"),
		fg:        s.Hex("#24292F"),
		cursor:    s.Hex("#0969DA"),
		selection: s.Hex("#B6D7FF"),
	},
	"solarized": {
		bg:        s.Hex("#002B36"),
		fg:        s.Hex("#839496"),
		cursor:    s.Hex("#93A1A1"),
		selection: s.Hex("#174B5A"),
	},
	"dracula": {
		bg:        s.Hex("#282A36"),
		fg:        s.Hex("#F8F8F2"),
		cursor:    s.Hex("#BD93F9"),
		selection: s.Hex("#44475A"),
	},
}

// Terminal settings normalization lives in internal/core; see terminal_settings_bridge.go.

func (d *desk) terminalAppearance() terminalAppearance {
	theme, ok := terminalThemes[normalizeTerminalTheme(d.settings.TerminalTheme)]
	if !ok {
		theme = terminalThemes["default"]
	}
	return terminalAppearance{
		font:        normalizeTerminalFontFamily(d.settings.TerminalFontFamily),
		size:        float32(normalizeTerminalFontSize(d.settings.TerminalFontSize)),
		lineHeight:  float32(normalizeTerminalLineHeight(d.settings.TerminalLineHeight)),
		padding:     float32(normalizeTerminalPadding(d.settings.TerminalPadding)),
		bg:          theme.bg,
		fg:          theme.fg,
		cursor:      theme.cursor,
		selection:   theme.selection,
		cursorStyle: normalizeTerminalCursorStyle(d.settings.TerminalCursorStyle),
	}
}

func terminalThemeLabel(key string) string {
	switch normalizeTerminalTheme(key) {
	case "light":
		return L("浅色")
	case "solarized":
		return "Solarized Dark"
	case "dracula":
		return "Dracula"
	default:
		return L("深色")
	}
}

func terminalThemeValue(label string) string {
	switch label {
	case L("浅色"):
		return "light"
	case "Solarized Dark":
		return "solarized"
	case "Dracula":
		return "dracula"
	default:
		return "default"
	}
}

func terminalCursorLabel(style string) string {
	switch normalizeTerminalCursorStyle(style) {
	case "bar":
		return L("竖线")
	case "underline":
		return L("下划线")
	default:
		return L("方块")
	}
}

func terminalCursorValue(label string) string {
	switch label {
	case L("竖线"):
		return "bar"
	case L("下划线"):
		return "underline"
	default:
		return "block"
	}
}

func terminalLineHeightLabel(v float64) string {
	return strconv.FormatFloat(normalizeTerminalLineHeight(v), 'f', -1, 64)
}

func terminalScrollbackLabel(v int) string {
	v = normalizeTerminalScrollback(v)
	if v >= 1000 {
		return strconv.Itoa(v/1000) + ",000"
	}
	return strconv.Itoa(v)
}

// applyTerminalScrollback updates live sessions after the setting is saved.
func (d *desk) applyTerminalScrollback() {
	n := normalizeTerminalScrollback(d.settings.TerminalScrollback)
	for _, ts := range d.terms {
		if ts != nil && ts.emu != nil {
			ts.emu.SetScrollbackSize(n)
		}
	}
	for _, ls := range d.locals {
		if ls != nil && ls.Term != nil && ls.Term.emu != nil {
			ls.Term.emu.SetScrollbackSize(n)
		}
	}
}

func terminalFontSizeLabel(v int) string {
	return strconv.Itoa(normalizeTerminalFontSize(v))
}

func terminalFontSizeValue(label string) int {
	v, _ := strconv.Atoi(strings.TrimSpace(label))
	return normalizeTerminalFontSize(v)
}

func terminalPaddingLabel(v int) string {
	return strconv.Itoa(normalizeTerminalPadding(v))
}

func terminalPaddingValue(label string) int {
	v, _ := strconv.Atoi(strings.TrimSpace(label))
	return normalizeTerminalPadding(v)
}

func terminalLineHeightValue(label string) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSpace(label), 64)
	return normalizeTerminalLineHeight(v)
}

func terminalScrollbackValue(label string) int {
	v, _ := strconv.Atoi(strings.ReplaceAll(strings.TrimSpace(label), ",", ""))
	return normalizeTerminalScrollback(v)
}
