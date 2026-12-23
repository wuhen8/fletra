package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/wuhen8/fletra/internal/commandblock"
)

func TestTerminalWaitForOutputUsesRollingTail(t *testing.T) {
	ts := newTermState()
	ts.trackTerminalOutput([]byte("Last login: today\r\n"))
	ts.trackTerminalOutput([]byte("root@host's pass"))
	done := make(chan bool, 1)
	go func() {
		done <- ts.waitForOutput("Password:", 200*time.Millisecond)
	}()
	select {
	case ok := <-done:
		t.Fatalf("wait returned before the prompt: %v", ok)
	case <-time.After(20 * time.Millisecond):
	}
	ts.trackTerminalOutput([]byte("word:"))
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("split prompt was not matched")
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("wait did not wake on matching output")
	}
	if ts.waitForOutput("Password:", 50*time.Millisecond) {
		t.Fatal("stale prompt matched after the previous wait")
	}
}

type blockCaptureWriter struct {
	data []byte
}

func (w *blockCaptureWriter) Write(p []byte) error {
	w.data = append(w.data, p...)
	return nil
}

func (w *blockCaptureWriter) Resize(cols, rows int) error { return nil }

func TestExecuteInteractiveBlockWritesInputOnly(t *testing.T) {
	app := newTestApp(t)
	defer app.Close()
	if err := app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	if err := app.SaveSecretVariable("ROOT_PASSWORD", "s3cret"); err != nil {
		t.Fatal(err)
	}
	actions, interactive, err := commandblock.Parse("ssh root@10.0.0.1\n{{@enter}}\n{{secret.ROOT_PASSWORD}}\n{{@enter}}")
	if err != nil || !interactive {
		t.Fatalf("parse = %v, %v", interactive, err)
	}
	d := &desk{app: app}
	ts := newTermState()
	w := &blockCaptureWriter{}
	for _, action := range actions {
		if err := d.executeBlockAction(ts, w, action); err != nil {
			t.Fatal(err)
		}
	}
	if string(w.data) != "ssh root@10.0.0.1\rs3cret\r" {
		t.Fatalf("writes = %q", w.data)
	}
	if got := string(ts.maskTerminalOutput([]byte("echo s3cret\n"))); got != "echo ***\n" {
		t.Fatalf("masked = %q", got)
	}
}

func TestExecuteInteractiveBlockWaitAndPrompt(t *testing.T) {
	d := &desk{}
	ts := newTermState()
	w := &blockCaptureWriter{}
	if err := d.executeBlockAction(ts, w, commandblock.Action{Kind: commandblock.KindWait, Timeout: 20 * time.Millisecond}); err != nil {
		t.Fatal(err)
	}
	if len(w.data) != 0 {
		t.Fatalf("wait wrote to the terminal: %q", w.data)
	}
	if err := d.executeBlockAction(ts, w, commandblock.Action{Kind: commandblock.KindExpect, Pattern: "Password:", Timeout: 20 * time.Millisecond}); err == nil {
		t.Fatal("missing prompt did not time out")
	}
	ts.trackTerminalOutput([]byte("Password:"))
	if err := d.executeBlockAction(ts, w, commandblock.Action{Kind: commandblock.KindExpect, Pattern: "password:", Timeout: 20 * time.Millisecond}); err != nil {
		t.Fatal(err)
	}
	if err := d.executeBlockAction(ts, w, commandblock.Action{Kind: commandblock.KindExpect, Pattern: "Password:", Timeout: 20 * time.Millisecond, Optional: true}); err != nil {
		t.Fatal(err)
	}
}

func TestEscapedSecretRefsStayLiteral(t *testing.T) {
	app := newTestApp(t)
	defer app.Close()
	if err := app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	if err := app.SaveSecretVariable("TOKEN", "value"); err != nil {
		t.Fatal(err)
	}
	if commandblock.HasUnescapedSecretRef(`echo \{{secret.TOKEN}}`) {
		t.Fatal("escaped secret counted as live")
	}
	expanded, values, err := commandblock.ExpandCommand(app.SecretVariableValue, `echo \{{secret.TOKEN}}`)
	if err != nil {
		t.Fatal(err)
	}
	if expanded != `echo {{secret.TOKEN}}` || len(values) != 0 {
		t.Fatalf("expanded = %q, values = %v", expanded, values)
	}
	expanded, values, err = commandblock.ExpandCommand(app.SecretVariableValue, `echo \{{literal}} {{secret.TOKEN}}`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(expanded, `\{{`) || !strings.Contains(expanded, `echo {{literal}} value`) || len(values) != 1 {
		t.Fatalf("expanded = %q, values = %v", expanded, values)
	}
	if !commandblock.HasUnescapedSecretRef(`echo {{secret.TOKEN}}`) {
		t.Fatal("live secret not detected")
	}
}
