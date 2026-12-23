package termlink

import (
	"regexp"
	"strings"
)

var urlPattern = regexp.MustCompile(`(?:https?://|www\.)[^\s<>"'` + "`" + `]+`)

// At returns the URL covering screen column x in a rendered line. columns maps
// each byte offset of line to its screen column, accounting for wide glyphs and
// gaps left by skipped cells. Bare www. links gain an https scheme.
func At(line string, columns []int, x int) string {
	if line == "" {
		return ""
	}
	index := -1
	for i, col := range columns {
		if col == x {
			index = i
			break
		}
		if col > x {
			break
		}
	}
	if index < 0 {
		return ""
	}
	for _, loc := range urlPattern.FindAllStringIndex(line, -1) {
		raw := strings.TrimRight(line[loc[0]:loc[1]], ".,;:!?)]}")
		start := len([]rune(line[:loc[0]]))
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
