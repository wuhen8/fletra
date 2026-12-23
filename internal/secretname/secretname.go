// Package secretname defines the single canonical naming and reference grammar
// for encrypted secret variables shared by the core store and command blocks.
package secretname

import (
	"regexp"
	"strings"
)

// NamePattern is the accepted shape for encrypted variable names.
var NamePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

// RefPattern matches {{secret.NAME}} references in commands and code blocks.
var RefPattern = regexp.MustCompile(`\{\{\s*secret\.([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)

// Normalize converts user input into the canonical variable name form.
func Normalize(name string) string {
	name = strings.ToUpper(strings.TrimSpace(name))
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	for strings.Contains(out, "__") {
		out = strings.ReplaceAll(out, "__", "_")
	}
	if out == "" {
		return ""
	}
	if out[0] >= '0' && out[0] <= '9' {
		out = "S_" + out
	}
	return out
}
