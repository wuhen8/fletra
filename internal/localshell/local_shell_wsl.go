package localshell

import "strings"

// parseWSLQuietList extracts distribution names from `wsl --list --quiet`.
// The quiet form has no header, which avoids localized "NAME / STATE /
// VERSION" lines being mistaken for a distribution.
func parseWSLQuietList(text string) []string {
	seen := map[string]bool{}
	var out []string
	for _, line := range strings.Split(text, "\n") {
		line = cleanWSLListLine(line)
		if line == "" || strings.HasPrefix(strings.ToLower(line), "windows subsystem") {
			continue
		}
		if !seen[line] {
			seen[line] = true
			out = append(out, line)
		}
	}
	return out
}

// parseWSLDefaultDistro reads the leading '*' that `wsl --list --verbose`
// places before the default distribution. Only the star line is used, so a
// localized column header is ignored.
func parseWSLDefaultDistro(text string) string {
	for _, line := range strings.Split(text, "\n") {
		line = cleanWSLListLine(line)
		if !strings.HasPrefix(line, "*") {
			continue
		}
		fields := strings.Fields(strings.TrimSpace(strings.TrimPrefix(line, "*")))
		if len(fields) > 0 {
			return fields[0]
		}
	}
	return ""
}

func cleanWSLListLine(line string) string {
	line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
	line = strings.ReplaceAll(line, "\x00", "")
	return strings.TrimSpace(line)
}
