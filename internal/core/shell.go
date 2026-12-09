package core

import "strings"

func ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}

func ShellQuoteInner(s string) string { return ShellQuote(s) }
