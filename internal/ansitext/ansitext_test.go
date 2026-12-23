package ansitext

import "testing"

func TestClean(t *testing.T) {
	in := []byte("\x1b]0;title\x07\x1b[31mred\x1b[0m\r\nnext\x00\x08")
	if got := Clean(in); got != "red\nnext" {
		t.Fatalf("Clean = %q", got)
	}
	if got := StripOSC("a\x1b]8;;https://x\x1b\\b"); got != "ab" {
		t.Fatalf("StripOSC = %q", got)
	}
	if got := StripCSI("a\x1b[1;2Hb\x1b[?25lc"); got != "abc" {
		t.Fatalf("StripCSI = %q", got)
	}
}
