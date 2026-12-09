package app

import "github.com/wuhen8/fletra/internal/core"

var (
	terminalFontSizes   = core.TerminalFontSizes
	terminalLineHeights = core.TerminalLineHeights
	terminalPaddings    = core.TerminalPaddings
	terminalScrollbacks = core.TerminalScrollbacks
)

func nearestInt(v int, options []int) int { return core.NearestInt(v, options) }

func normalizeTerminalFontFamily(v string) string { return core.NormalizeTerminalFontFamily(v) }

func normalizeTerminalFontSize(v int) int { return core.NormalizeTerminalFontSize(v) }

func normalizeTerminalLineHeight(v float64) float64 { return core.NormalizeTerminalLineHeight(v) }

func normalizeTerminalPadding(v int) int { return core.NormalizeTerminalPadding(v) }

func normalizeTerminalTheme(v string) string { return core.NormalizeTerminalTheme(v) }

func normalizeTerminalCursorStyle(v string) string { return core.NormalizeTerminalCursorStyle(v) }

func normalizeTerminalScrollback(v int) int { return core.NormalizeTerminalScrollback(v) }

func normalizeTerminalSettings(s *Settings) bool { return core.NormalizeTerminalSettings(s) }
