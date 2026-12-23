package termsearch

import (
	"regexp"
	"unicode/utf8"
)

// Range is a half-open match interval in rune offsets.
type Range struct {
	Start int
	End   int
}

// Find returns non-overlapping matches of query in text. Plain-text search
// folds ASCII case when caseSensitive is false; regex search uses Go syntax
// and the same case flag. ok is false when a regular expression is invalid.
// limit caps the number of returned matches; zero or less means no cap.
func Find(text, query string, regex, caseSensitive bool, limit int) ([]Range, bool) {
	if query == "" {
		return nil, true
	}
	if regex {
		pat := query
		if !caseSensitive {
			pat = "(?i)" + pat
		}
		re, err := regexp.Compile(pat)
		if err != nil {
			return nil, false
		}
		var out []Range
		for _, loc := range re.FindAllStringIndex(text, -1) {
			if loc[0] == loc[1] {
				continue
			}
			out = append(out, Range{
				Start: utf8.RuneCountInString(text[:loc[0]]),
				End:   utf8.RuneCountInString(text[:loc[1]]),
			})
			if limit > 0 && len(out) >= limit {
				break
			}
		}
		return out, true
	}
	q := []rune(query)
	hay := []rune(text)
	if !caseSensitive {
		q = []rune(asciiLower(query))
		hay = []rune(asciiLower(text))
	}
	var out []Range
	for start := 0; start+len(q) <= len(hay); start++ {
		matched := true
		for i := range q {
			if hay[start+i] != q[i] {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		out = append(out, Range{Start: start, End: start + len(q)})
		if limit > 0 && len(out) >= limit {
			break
		}
		start += len(q) - 1
	}
	return out, true
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}
