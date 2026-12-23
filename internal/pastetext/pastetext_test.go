package pastetext

import "testing"

func TestPromptTextUnwrapsOnlyWholeFence(t *testing.T) {
	raw := "```bash\necho one\necho two\n```"
	got, fenced := PromptText(raw)
	if !fenced || got != "echo one\necho two" {
		t.Fatalf("unwrapped = %q, %v", got, fenced)
	}
	for _, embedded := range []string{
		"before\n```bash\necho one\n```\nafter",
		"```bash\necho one\n```\nmore",
	} {
		if got, fenced := PromptText(embedded); fenced || got != embedded {
			t.Fatalf("embedded fence changed: %q, %v", got, fenced)
		}
	}
}

func TestMultilineAndLineCount(t *testing.T) {
	if HasMultiline("ls -la") || !HasMultiline("ls\npwd") || !HasMultiline("ls\r\npwd") {
		t.Fatal("multiline detection failed")
	}
	if got := LineCount("a\r\nb\nc"); got != 3 {
		t.Fatalf("LineCount = %d", got)
	}
	if LineCount("") != 0 || !TrailingNewline("a\n") || TrailingNewline("a") {
		t.Fatal("empty/trailing detection failed")
	}
}
