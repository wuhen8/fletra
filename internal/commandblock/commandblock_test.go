package commandblock

import (
	"strings"
	"testing"
	"time"
)

func TestParseKeepsEnterExplicit(t *testing.T) {
	src := `ssh root@10.0.0.1
{{@enter}}
{{@expect "Password:" 5s}}
{{secret.ROOT_PASSWORD}}
{{@enter}}
whoami
{{@enter}}`
	actions, interactive, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if !interactive || len(actions) != 7 {
		t.Fatalf("actions = %#v", actions)
	}
	if actions[0].Kind != KindText || actions[0].Text != "ssh root@10.0.0.1" {
		t.Fatalf("first action = %#v", actions[0])
	}
	if actions[1].Kind != KindEnter {
		t.Fatalf("second action = %#v", actions[1])
	}
	if actions[2].Kind != KindExpect || actions[2].Pattern != "Password:" || actions[2].Timeout != 5*time.Second || actions[2].Optional {
		t.Fatalf("expect action = %#v", actions[2])
	}
	if actions[3].Kind != KindSecret || actions[3].Secret != "ROOT_PASSWORD" {
		t.Fatalf("secret action = %#v", actions[3])
	}
	if actions[4].Kind != KindEnter || actions[5].Text != "whoami" || actions[6].Kind != KindEnter {
		t.Fatalf("tail actions = %#v", actions[4:])
	}
}

func TestParsePlainTextDoesNotEnter(t *testing.T) {
	actions, interactive, err := Parse("echo hello\nwhoami")
	if err != nil {
		t.Fatal(err)
	}
	if interactive || len(actions) != 1 || actions[0].Text != "echo hellowhoami" {
		t.Fatalf("plain block actions = %#v, interactive = %v", actions, interactive)
	}
}

func TestParseEscapes(t *testing.T) {
	actions, interactive, err := Parse(`printf '\{{@enter}} \{\{secret.TOKEN\}\}'`)
	if err != nil {
		t.Fatal(err)
	}
	if interactive {
		t.Fatal("escaped tokens must stay literal")
	}
	text, values, err := ExpandText(nil, actions[0].Text)
	if err != nil {
		t.Fatal(err)
	}
	if text != `printf '{{@enter}} {{secret.TOKEN}}'` || len(values) != 0 {
		t.Fatalf("expanded = %q, values = %v", text, values)
	}
}

func TestExpandTextInlineSecret(t *testing.T) {
	lookup := func(name string) string {
		if name == "TOKEN" {
			return "a b"
		}
		return ""
	}
	text, values, err := ExpandText(lookup, `curl -H "X: {{secret.TOKEN}}"`)
	if err != nil {
		t.Fatal(err)
	}
	if text != `curl -H "X: a b"` || len(values) != 1 || values[0] != "a b" {
		t.Fatalf("expanded = %q, values = %v", text, values)
	}
	if _, _, err := ExpandText(lookup, "echo {{secret.MISSING}}"); err == nil {
		t.Fatal("missing secret accepted")
	}
	if _, _, err := ExpandText(lookup, "echo {{@enter}}"); err == nil {
		t.Fatal("inline action accepted")
	}
}

func TestParseActions(t *testing.T) {
	src := `{{@wait 3}}
{{@key ctrl-c}}
{{@expect? "yes/no" 4s}}
{{@secret.TOKEN}}`
	actions, interactive, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if !interactive || len(actions) != 4 {
		t.Fatalf("actions = %#v", actions)
	}
	if actions[0].Kind != KindWait || actions[0].Timeout != 3*time.Second {
		t.Fatalf("wait = %#v", actions[0])
	}
	if actions[1].Kind != KindKey || string(actions[1].Bytes) != "\x03" {
		t.Fatalf("key = %#v", actions[1])
	}
	if actions[2].Kind != KindExpect || !actions[2].Optional || actions[2].Timeout != 4*time.Second {
		t.Fatalf("optional expect = %#v", actions[2])
	}
	if actions[3].Kind != KindSecret || actions[3].Secret != "TOKEN" {
		t.Fatalf("secret = %#v", actions[3])
	}
}

func TestParseRejectsBadTokens(t *testing.T) {
	cases := []string{
		"{{@enter}} extra",
		"{{@wait nope}}",
		"{{@key nope}}",
		"{{@expect}}",
		"echo {{@enter}}",
	}
	for _, src := range cases {
		if _, _, err := Parse(src); err == nil {
			t.Fatalf("accepted invalid block %q", src)
		}
	}
}

func TestPreview(t *testing.T) {
	src := `ssh root@10.0.0.1
{{@enter}}
{{@expect "Password:" 5s}}
{{secret.ROOT_PASSWORD}}
{{@enter}}`
	lines, interactive, err := Preview(src)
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

func TestEscapedSecretRefsStayLiteral(t *testing.T) {
	lookup := func(name string) string {
		if name == "TOKEN" {
			return "value"
		}
		return ""
	}
	if HasUnescapedSecretRef(`echo \{{secret.TOKEN}}`) {
		t.Fatal("escaped secret counted as live")
	}
	expanded, values, err := ExpandCommand(lookup, `echo \{{secret.TOKEN}}`)
	if err != nil {
		t.Fatal(err)
	}
	if expanded != `echo {{secret.TOKEN}}` || len(values) != 0 {
		t.Fatalf("expanded = %q, values = %v", expanded, values)
	}
	expanded, values, err = ExpandCommand(lookup, `echo \{{literal}} {{secret.TOKEN}}`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(expanded, `\{{`) || expanded != `echo {{literal}} value` || len(values) != 1 {
		t.Fatalf("expanded = %q, values = %v", expanded, values)
	}
	if !HasUnescapedSecretRef(`echo {{secret.TOKEN}}`) {
		t.Fatal("live secret not detected")
	}
}
