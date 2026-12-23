package ui

import "github.com/wuhen8/fletra/internal/termlink"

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
	return termlink.At(text, cols, pos.x)
}
