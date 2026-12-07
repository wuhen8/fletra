package main

import (
	"strings"
	"testing"
)

func TestPastePromptUnwrapsOnlyWholeFence(t *testing.T) {
	raw := "```bash\necho one\necho two\n```"
	got, fenced := pastePromptText(raw)
	if !fenced {
		t.Fatal("whole fenced block was not unwrapped")
	}
	if got != "echo one\necho two" {
		t.Fatalf("unwrapped = %q", got)
	}
	raw = "before\n```bash\necho one\n```\nafter"
	got, fenced = pastePromptText(raw)
	if fenced || got != raw {
		t.Fatalf("embedded fence changed: %q, %v", got, fenced)
	}
	raw = "```bash\necho one\n```\nmore"
	got, fenced = pastePromptText(raw)
	if fenced || got != raw {
		t.Fatalf("fence with trailing text changed: %q, %v", got, fenced)
	}
}

func TestMultilinePasteDetection(t *testing.T) {
	if hasMultilinePaste("ls -la") {
		t.Fatal("single line needs no confirmation")
	}
	if !hasMultilinePaste("ls\npwd") {
		t.Fatal("LF was not detected")
	}
	if !hasMultilinePaste("ls\r\npwd") {
		t.Fatal("CRLF was not detected")
	}
	if got := pasteLineCount("a\r\nb\nc"); got != 3 {
		t.Fatalf("line count = %d", got)
	}
}

func TestConfirmPasteSendsOnlyEditedText(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts := &termState{shell: &fakeTermWriter{}, connKey: "t"}
	d.terms["t"] = ts
	d.openPastePrompt(ts, "```\necho one\necho two\n```\n")
	if !d.pastePrompt.Open {
		t.Fatal("prompt did not open")
	}
	if strings.Contains(d.pastePrompt.Text, "```") {
		t.Fatalf("fence survived: %q", d.pastePrompt.Text)
	}
	d.pastePrompt.Text = "echo one"
	d.confirmPastePrompt()
	if d.pastePrompt.Open {
		t.Fatal("prompt stayed open after confirm")
	}
	if got := ts.shell.(*fakeTermWriter).String(); got != "echo one" {
		t.Fatalf("sent %q", got)
	}
}

func TestPastePromptRefusesClosedTerminal(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	ts := &termState{shell: &fakeTermWriter{}}
	d.openPastePrompt(ts, "a\nb")
	d.confirmPastePrompt()
	if got := ts.shell.(*fakeTermWriter).String(); got != "" {
		t.Fatalf("closed terminal received %q", got)
	}
}
