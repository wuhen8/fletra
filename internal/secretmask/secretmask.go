// Package secretmask masks encrypted variable values in streaming terminal
// output while handling values split across consecutive reads.
package secretmask

import (
	"bytes"
	"sort"
	"strings"
)

// Masker replaces known encrypted values in terminal output. It keeps the
// longest possible suffix that could still be the beginning of a value, so a
// secret split across two PTY reads is never printed.
type Masker struct {
	values  []string
	pending []byte
}

// Add registers additional values to redact. Empty and duplicate values are
// ignored; longer values are matched first.
func (m *Masker) Add(values ...string) {
	seen := map[string]bool{}
	for _, value := range m.values {
		seen[value] = true
	}
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		m.values = append(m.values, value)
	}
	sort.Slice(m.values, func(i, j int) bool {
		if len(m.values[i]) != len(m.values[j]) {
			return len(m.values[i]) > len(m.values[j])
		}
		return m.values[i] < m.values[j]
	})
}

// Filter masks complete values and buffers a trailing partial match until the
// next read or Flush.
func (m *Masker) Filter(data []byte) []byte {
	if len(m.values) == 0 {
		m.pending = nil
		return data
	}
	buf := data
	if len(m.pending) > 0 {
		buf = append(m.pending, data...)
	}
	out := make([]byte, 0, len(buf))
	i := 0
	for i < len(buf) {
		matched := -1
		for vi, value := range m.values {
			if bytes.HasPrefix(buf[i:], []byte(value)) {
				matched = vi
				break
			}
		}
		if matched >= 0 {
			out = append(out, '*', '*', '*')
			i += len(m.values[matched])
			continue
		}
		if suffixCouldStartSecret(buf[i:], m.values) {
			break
		}
		out = append(out, buf[i])
		i++
	}
	m.pending = append([]byte(nil), buf[i:]...)
	return out
}

func suffixCouldStartSecret(suffix []byte, values []string) bool {
	for _, value := range values {
		if len(suffix) < len(value) && bytes.HasPrefix([]byte(value), suffix) {
			return true
		}
	}
	return false
}

// Flush returns any buffered partial value without masking it.
func (m *Masker) Flush() []byte {
	out := m.pending
	m.pending = nil
	return out
}

// Redact replaces every complete known value in text.
func (m *Masker) Redact(text string) string {
	for _, value := range m.values {
		text = strings.ReplaceAll(text, value, "***")
	}
	return text
}
