package core

import "strings"

var TerminalFontSizes = []int{11, 12, 13, 14, 15, 16, 18, 20}
var TerminalLineHeights = []float64{1.0, 1.1, 1.2, 1.22, 1.3, 1.4, 1.6}
var TerminalPaddings = []int{0, 4, 8, 12, 16}
var TerminalScrollbacks = []int{1000, 5000, 10000, 20000, 50000}

func NearestInt(v int, options []int) int {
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

func NormalizeTerminalFontFamily(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "monospace"
	}
	return v
}

func NormalizeTerminalFontSize(v int) int {
	if v <= 0 {
		return 13
	}
	return NearestInt(v, TerminalFontSizes)
}

func NormalizeTerminalLineHeight(v float64) float64 {
	if v <= 0 {
		return 1.22
	}
	best := TerminalLineHeights[0]
	diff := v - best
	if diff < 0 {
		diff = -diff
	}
	for _, n := range TerminalLineHeights[1:] {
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

func NormalizeTerminalPadding(v int) int {
	if v < 0 {
		return 0
	}
	return NearestInt(v, TerminalPaddings)
}

func NormalizeTerminalTheme(v string) string {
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

func NormalizeTerminalCursorStyle(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "bar":
		return "bar"
	case "underline":
		return "underline"
	default:
		return "block"
	}
}

func NormalizeTerminalScrollback(v int) int {
	if v <= 0 {
		return 10000
	}
	return NearestInt(v, TerminalScrollbacks)
}

// normalizeTerminalSettings fills defaults for fields that were absent in an
// older config and snaps all enum-like appearance values to supported values.
func NormalizeTerminalSettings(s *Settings) bool {
	changed := false
	if v := NormalizeTerminalFontFamily(s.TerminalFontFamily); v != s.TerminalFontFamily {
		s.TerminalFontFamily = v
		changed = true
	}
	if v := NormalizeTerminalFontSize(s.TerminalFontSize); v != s.TerminalFontSize {
		s.TerminalFontSize = v
		changed = true
	}
	if v := NormalizeTerminalLineHeight(s.TerminalLineHeight); v != s.TerminalLineHeight {
		s.TerminalLineHeight = v
		changed = true
	}
	if v := NormalizeTerminalPadding(s.TerminalPadding); v != s.TerminalPadding {
		s.TerminalPadding = v
		changed = true
	}
	if v := NormalizeTerminalTheme(s.TerminalTheme); v != s.TerminalTheme {
		s.TerminalTheme = v
		changed = true
	}
	if v := NormalizeTerminalCursorStyle(s.TerminalCursorStyle); v != s.TerminalCursorStyle {
		s.TerminalCursorStyle = v
		changed = true
	}
	if v := NormalizeTerminalScrollback(s.TerminalScrollback); v != s.TerminalScrollback {
		s.TerminalScrollback = v
		changed = true
	}
	return changed
}
