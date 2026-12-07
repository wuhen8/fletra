package main

import (
	"regexp"
	"strings"
)

var termURLPattern = regexp.MustCompile(`(?:https?://|www\.)[^\s<>"'` + "`" + `]+`)

// termLinkAt returns a URL at the terminal position: an OSC 8 hyperlink or a
// URL printed as text. URLs keep their punctuation out of the link.
func termLinkAt(ts *termState, pos termPos) string {
	if ts == nil || ts.emu == nil {
		return ""
	}
	history := ts.screenHistory()
	if cell := termCellAt(ts.emu, history, pos.line, pos.x); cell != nil && cell.Link.URL != "" {
		return cell.Link.URL
	}
	text, cols := termLineParts(ts, pos.line)
	if text == "" {
		return ""
	}
	index := -1
	for i := 0; i < len(cols); i++ {
		if cols[i] == pos.x {
			index = i
			break
		}
		if cols[i] > pos.x {
			break
		}
	}
	if index < 0 {
		return ""
	}
	for _, loc := range termURLPattern.FindAllStringIndex(text, -1) {
		raw := text[loc[0]:loc[1]]
		raw = strings.TrimRight(raw, ".,;:!?)]}")
		start := len([]rune(text[:loc[0]]))
		end := start + len([]rune(raw))
		if index < start || index >= end {
			continue
		}
		if strings.HasPrefix(strings.ToLower(raw), "www.") {
			raw = "https://" + raw
		}
		return raw
	}
	return ""
}
