package ui

import (
	"strings"
	"testing"
)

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
