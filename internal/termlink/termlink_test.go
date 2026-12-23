package termlink

import "testing"

func TestAt(t *testing.T) {
	line := "see https://example.com/docs."
	target := "https://example.com/docs"
	if got := At(line, []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28}, 8); got != target {
		t.Fatalf("At = %q, want %q", got, target)
	}
	if got := At("visit www.example.com now", []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23}, 8); got != "https://www.example.com" {
		t.Fatalf("bare www = %q", got)
	}
	if got := At("plain text", []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, 3); got != "" {
		t.Fatalf("unexpected link %q", got)
	}
}
