package main

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// terminalAppearance is the small, render-only snapshot of the terminal
// preferences. It is read on the UI thread while painting, so changing the
// settings takes effect immediately without rebuilding a session.
type terminalAppearance struct {
	font        string
	size        float32
	lineHeight  float32
	padding     float32
	bg          ui.Color
	fg          ui.Color
	cursor      ui.Color
	selection   ui.Color
	cursorStyle string
}

type terminalTheme struct {
	bg, fg, cursor, selection ui.Color
}

var terminalThemes = map[string]terminalTheme{
	"default": {
		bg:        ui.RGB(9, 12, 17),
		fg:        ui.RGB(216, 225, 234),
		cursor:    ui.RGB(88, 166, 255),
		selection: ui.RGB(38, 79, 120),
	},
	"light": {
		bg:        ui.Hex("#F6F8FA"),
		fg:        ui.Hex("#24292F"),
		cursor:    ui.Hex("#0969DA"),
		selection: ui.Hex("#B6D7FF"),
	},
	"solarized": {
		bg:        ui.Hex("#002B36"),
		fg:        ui.Hex("#839496"),
		cursor:    ui.Hex("#93A1A1"),
		selection: ui.Hex("#174B5A"),
	},
	"dracula": {
		bg:        ui.Hex("#282A36"),
		fg:        ui.Hex("#F8F8F2"),
		cursor:    ui.Hex("#BD93F9"),
		selection: ui.Hex("#44475A"),
	},
}

var terminalFontSizes = []int{11, 12, 13, 14, 15, 16, 18, 20}
var terminalLineHeights = []float64{1.0, 1.1, 1.2, 1.22, 1.3, 1.4, 1.6}
var terminalPaddings = []int{0, 4, 8, 12, 16}
var terminalScrollbacks = []int{1000, 5000, 10000, 20000, 50000}

func nearestInt(v int, options []int) int {
	best := options[0]
	diff := v - best
	if diff < 0 {
		diff = -diff
	}
	for _, n := range options[1:] {
		d := v - n
		if d < 0 {
			d = -d
		}
		if d < diff {
			best, diff = n, d
		}
	}
	return best
}

func normalizeTerminalFontFamily(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "monospace"
	}
	return v
}

func normalizeTerminalFontSize(v int) int {
	if v <= 0 {
		return 13
	}
	return nearestInt(v, terminalFontSizes)
}

func normalizeTerminalLineHeight(v float64) float64 {
	if v <= 0 {
		return 1.22
	}
	best := terminalLineHeights[0]
	diff := v - best
	if diff < 0 {
		diff = -diff
	}
	for _, n := range terminalLineHeights[1:] {
		d := v - n
		if d < 0 {
			d = -d
		}
		if d < diff {
			best, diff = n, d
		}
	}
	return best
}

func normalizeTerminalPadding(v int) int {
	if v < 0 {
		return 0
	}
	return nearestInt(v, terminalPaddings)
}

func normalizeTerminalTheme(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "light":
		return "light"
	case "solarized":
		return "solarized"
	case "dracula":
		return "dracula"
	default:
		return "default"
	}
}

func normalizeTerminalCursorStyle(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "bar":
		return "bar"
	case "underline":
		return "underline"
	default:
		return "block"
	}
}

func normalizeTerminalScrollback(v int) int {
	if v <= 0 {
		return 10000
	}
	return nearestInt(v, terminalScrollbacks)
}

// normalizeTerminalSettings fills defaults for fields that were absent in an
// older config and snaps all enum-like appearance values to supported values.
func normalizeTerminalSettings(s *Settings) bool {
	changed := false
	if v := normalizeTerminalFontFamily(s.TerminalFontFamily); v != s.TerminalFontFamily {
		s.TerminalFontFamily = v
		changed = true
	}
	if v := normalizeTerminalFontSize(s.TerminalFontSize); v != s.TerminalFontSize {
		s.TerminalFontSize = v
		changed = true
	}
	if v := normalizeTerminalLineHeight(s.TerminalLineHeight); v != s.TerminalLineHeight {
		s.TerminalLineHeight = v
		changed = true
	}
	if v := normalizeTerminalPadding(s.TerminalPadding); v != s.TerminalPadding {
		s.TerminalPadding = v
		changed = true
	}
	if v := normalizeTerminalTheme(s.TerminalTheme); v != s.TerminalTheme {
		s.TerminalTheme = v
		changed = true
	}
	if v := normalizeTerminalCursorStyle(s.TerminalCursorStyle); v != s.TerminalCursorStyle {
		s.TerminalCursorStyle = v
		changed = true
	}
	if v := normalizeTerminalScrollback(s.TerminalScrollback); v != s.TerminalScrollback {
		s.TerminalScrollback = v
		changed = true
	}
	return changed
}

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
