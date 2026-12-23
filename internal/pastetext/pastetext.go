package pastetext

import "strings"

// HasMultiline reports whether pasted text contains line breaks.
func HasMultiline(text string) bool {
	return strings.ContainsAny(text, "\r\n")
}

// PromptText unwraps a clipboard-sized fenced code block. Only a block that
// is the entire clipboard is unwrapped; a fence inside a larger script stays
// untouched because stripping it would change the script.
func PromptText(raw string) (string, bool) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	trimmed := strings.TrimSpace(normalized)
	lines := strings.Split(trimmed, "\n")
	if len(lines) < 3 {
		return raw, false
	}
	if !strings.HasPrefix(strings.TrimSpace(lines[0]), "```") {
		return raw, false
	}
	if strings.TrimSpace(lines[len(lines)-1]) != "```" {
		return raw, false
	}
	for _, line := range lines[1 : len(lines)-1] {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			return raw, false
		}
	}
	inner := strings.Join(lines[1:len(lines)-1], "\n")
	inner = strings.TrimRight(inner, "\n")
	return inner, true
}

// TrailingNewline reports whether text ends with a line break.
func TrailingNewline(text string) bool {
	return strings.HasSuffix(text, "\n") || strings.HasSuffix(text, "\r")
}

// LineCount counts logical lines after normalizing CRLF and CR endings.
func LineCount(text string) int {
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	if normalized == "" {
		return 0
	}
	return strings.Count(normalized, "\n") + 1
}
