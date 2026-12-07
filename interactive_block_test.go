package main

import (
	"strings"
	"testing"
	"time"
)

func TestParseInteractiveBlockKeepsEnterExplicit(t *testing.T) {
	src := `ssh root@10.0.0.1
{{@enter}}
{{@expect "Password:" 5s}}
{{secret.ROOT_PASSWORD}}
{{@enter}}
whoami
{{@enter}}`
	actions, interactive, err := parseInteractiveBlock(src)
	if err != nil {
		t.Fatal(err)
	}
	if !interactive {
		t.Fatal("block was not detected as interactive")
	}
	if len(actions) != 7 {
		t.Fatalf("actions = %#v", actions)
	}
	if actions[0].Kind != blockActionText || actions[0].Text != "ssh root@10.0.0.1" {
		t.Fatalf("first action = %#v", actions[0])
	}
	if actions[1].Kind != blockActionEnter {
		t.Fatalf("second action = %#v", actions[1])
	}
	if actions[2].Kind != blockActionExpect || actions[2].Pattern != "Password:" || actions[2].Timeout != 5*time.Second || actions[2].Optional {
		t.Fatalf("expect action = %#v", actions[2])
	}
	if actions[3].Kind != blockActionSecret || actions[3].Secret != "ROOT_PASSWORD" {
		t.Fatalf("secret action = %#v", actions[3])
	}
	if actions[4].Kind != blockActionEnter || actions[5].Text != "whoami" || actions[6].Kind != blockActionEnter {
		t.Fatalf("tail actions = %#v", actions[4:])
	}
}

func TestParseInteractiveBlockPlainTextDoesNotEnter(t *testing.T) {
	actions, interactive, err := parseInteractiveBlock("echo hello\nwhoami")
	if err != nil {
		t.Fatal(err)
	}
	if interactive {
		t.Fatal("plain block must use the normal command path")
	}
	if len(actions) != 1 || actions[0].Text != "echo hellowhoami" {
		t.Fatalf("plain block actions = %#v", actions)
	}
}

func TestParseInteractiveBlockEscapes(t *testing.T) {
	actions, interactive, err := parseInteractiveBlock(`printf '\{{@enter}} \{\{secret.TOKEN\}\}'`)
	if err != nil {
		t.Fatal(err)
	}
	if interactive {
		t.Fatal("escaped tokens must stay literal")
	}
	text, values, err := expandInteractiveText(nil, actions[0].Text)
	if err != nil {
		t.Fatal(err)
	}
	if text != `printf '{{@enter}} {{secret.TOKEN}}'` || len(values) != 0 {
		t.Fatalf("expanded = %q, values = %v", text, values)
	}
}

func TestExpandInteractiveTextInlineSecret(t *testing.T) {
	app := newTestApp(t)
	defer app.Close()
	if err := app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	if err := app.SaveSecretVariable("TOKEN", "a b"); err != nil {
		t.Fatal(err)
	}
	text, values, err := expandInteractiveText(app, `curl -H "X: {{secret.TOKEN}}"`)
	if err != nil {
		t.Fatal(err)
	}
	if text != `curl -H "X: a b"` || len(values) != 1 || values[0] != "a b" {
		t.Fatalf("expanded = %q, values = %v", text, values)
	}
	if _, _, err := expandInteractiveText(app, "echo {{secret.MISSING}}"); err == nil {
		t.Fatal("missing secret accepted")
	}
	if _, _, err := expandInteractiveText(app, "echo {{@enter}}"); err == nil {
		t.Fatal("inline action accepted")
	}
}

func TestParseInteractiveBlockActions(t *testing.T) {
	src := `{{@wait 3}}
{{@key ctrl-c}}
{{@expect? "yes/no" 4s}}
{{@secret.TOKEN}}`
	actions, interactive, err := parseInteractiveBlock(src)
	if err != nil {
		t.Fatal(err)
	}
	if !interactive || len(actions) != 4 {
		t.Fatalf("actions = %#v", actions)
	}
	if actions[0].Kind != blockActionWait || actions[0].Timeout != 3*time.Second {
		t.Fatalf("wait = %#v", actions[0])
	}
	if actions[1].Kind != blockActionKey || string(actions[1].Bytes) != "\x03" {
		t.Fatalf("key = %#v", actions[1])
	}
	if actions[2].Kind != blockActionExpect || !actions[2].Optional || actions[2].Timeout != 4*time.Second {
		t.Fatalf("optional expect = %#v", actions[2])
	}
	if actions[3].Kind != blockActionSecret || actions[3].Secret != "TOKEN" {
		t.Fatalf("secret = %#v", actions[3])
	}
}

func TestParseInteractiveBlockRejectsBadTokens(t *testing.T) {
	cases := []string{
		"{{@enter}} extra",
		"{{@wait nope}}",
		"{{@key nope}}",
		"{{@expect}}",
		"echo {{@enter}}",
	}
	for _, src := range cases {
		if _, _, err := parseInteractiveBlock(src); err == nil {
			t.Fatalf("accepted invalid block %q", src)
		}
	}
}

func TestInteractiveBlockPreview(t *testing.T) {
	src := `ssh root@10.0.0.1
{{@enter}}
{{@expect "Password:" 5s}}
{{secret.ROOT_PASSWORD}}
{{@enter}}`
	lines, interactive, err := interactiveBlockPreview(src)
	if err != nil {
		t.Fatal(err)
	}
	if !interactive || len(lines) != 5 {
		t.Fatalf("preview = %#v", lines)
	}
	if !strings.Contains(lines[0], "ssh root@") || !strings.Contains(lines[2], "Password:") || !strings.Contains(lines[3], "ROOT_PASSWORD") {
		t.Fatalf("preview = %#v", lines)
	}
}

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
	actions, interactive, err := parseInteractiveBlock("ssh root@10.0.0.1\n{{@enter}}\n{{secret.ROOT_PASSWORD}}\n{{@enter}}")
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
	if err := d.executeBlockAction(ts, w, blockAction{Kind: blockActionWait, Timeout: 20 * time.Millisecond}); err != nil {
		t.Fatal(err)
	}
	if len(w.data) != 0 {
		t.Fatalf("wait wrote to the terminal: %q", w.data)
	}
	if err := d.executeBlockAction(ts, w, blockAction{Kind: blockActionExpect, Pattern: "Password:", Timeout: 20 * time.Millisecond}); err == nil {
		t.Fatal("missing prompt did not time out")
	}
	ts.trackTerminalOutput([]byte("Password:"))
	if err := d.executeBlockAction(ts, w, blockAction{Kind: blockActionExpect, Pattern: "password:", Timeout: 20 * time.Millisecond}); err != nil {
		t.Fatal(err)
	}
	if err := d.executeBlockAction(ts, w, blockAction{Kind: blockActionExpect, Pattern: "Password:", Timeout: 20 * time.Millisecond, Optional: true}); err != nil {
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
	if hasUnescapedSecretRef(`echo \{{secret.TOKEN}}`) {
		t.Fatal("escaped secret counted as live")
	}
	expanded, values, err := expandTerminalSecretCommand(app, `echo \{{secret.TOKEN}}`)
	if err != nil {
		t.Fatal(err)
	}
	if expanded != `echo {{secret.TOKEN}}` || len(values) != 0 {
		t.Fatalf("expanded = %q, values = %v", expanded, values)
	}
	expanded, values, err = expandTerminalSecretCommand(app, `echo \{{literal}} {{secret.TOKEN}}`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(expanded, `\{{`) || !strings.Contains(expanded, `echo {{literal}} value`) || len(values) != 1 {
		t.Fatalf("expanded = %q, values = %v", expanded, values)
	}
	if !hasUnescapedSecretRef(`echo {{secret.TOKEN}}`) {
		t.Fatal("live secret not detected")
	}
}
