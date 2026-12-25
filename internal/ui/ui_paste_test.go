package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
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

func TestMultilinePastePromptShowsWithoutExtraClick(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h, err := NewHosts(d.app).Save(HostInput{Name: "term", Address: "127.0.0.1", Port: 22, Username: "root", AuthMode: AuthAuto})
	if err != nil {
		t.Fatal(err)
	}
	d.reloadHosts()
	d.ensureHostTab(h.ID)
	ts := d.termFor(h.ID)
	w := &recordingTermWriter{}
	ts.shell = w
	ts.emu.Write([]byte("ready\n"))
	d.clipboardRead = func() (string, error) { return "echo one\necho two", nil }
	d.openHost(h.ID)
	tt := ui.NewTester(d.rootView, 1200, 820)
	frameT(d, tt)
	rect, ok := tt.Find("主机终端 term")
	if !ok {
		t.Fatalf("terminal canvas missing: %v", tt.Texts())
	}
	tt.RightClickAt(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
	if !tt.HasText("粘贴") {
		t.Fatalf("terminal menu missing paste: %v", tt.Texts())
	}
	if err := tt.Click("粘贴"); err != nil {
		t.Fatal(err)
	}
	// A multiline paste opens a modal declaration. Pump frames only, with no
	// pointer/keyboard click, to prove the dialog arrives on its own.
	tt.Frame()
	tt.Frame()
	if !d.pastePrompt.Open {
		t.Fatal("multiline paste prompt state did not open")
	}
	if !tt.HasText("粘贴多行文本") || !tt.HasText("待粘贴内容") {
		t.Fatalf("multiline paste prompt not visible without another click: %v", tt.Texts())
	}
	if err := tt.Click("粘贴"); err != nil {
		t.Fatal(err)
	}
	if got := w.text(); got != "echo one\necho two" {
		t.Fatalf("confirmed multiline paste = %q", got)
	}
	if d.pastePrompt.Open {
		t.Fatal("prompt remained open after confirm")
	}
}
