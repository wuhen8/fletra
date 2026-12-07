package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSecretVariablesNeedPasswordAndStayHidden(t *testing.T) {
	app := newTestApp(t)
	defer app.Close()

	if err := app.SaveSecretVariable("DEPLOY_TOKEN", "s3cret value"); err == nil {
		t.Fatal("secret saved without a protection password")
	}
	if err := app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	if !app.SecretProtectionEnabled() || !app.VerifySecretProtection("localpw") {
		t.Fatal("protection password not active")
	}
	if app.VerifySecretProtection("wrong") {
		t.Fatal("wrong password accepted")
	}
	if err := app.SaveSecretVariable("deploy-token", "s3cret value"); err != nil {
		t.Fatal(err)
	}
	if names := app.SecretVariableNames(); len(names) != 1 || names[0] != "DEPLOY_TOKEN" {
		t.Fatalf("names = %v", names)
	}
	if got := app.SecretVariableValue("DEPLOY_TOKEN"); got != "s3cret value" {
		t.Fatalf("value = %q", got)
	}
	settings := app.store.Settings()
	raw, err := json.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "s3cret value") || strings.Contains(string(raw), "localpw") {
		t.Fatalf("settings leaked a secret: %s", raw)
	}
	if settings.SecretProtectHash == "" || settings.SecretProtectSalt == "" {
		t.Fatal("missing password hash")
	}
	if err := app.SetSecretProtectionPassword("wrong", "newpass"); err == nil {
		t.Fatal("changed password without the old one")
	}
	if err := app.SetSecretProtectionPassword("localpw", "newpass"); err != nil {
		t.Fatal(err)
	}
	if app.VerifySecretProtection("localpw") || !app.VerifySecretProtection("newpass") {
		t.Fatal("password rotation failed")
	}
	if err := app.DeleteSecretVariable("DEPLOY_TOKEN"); err != nil {
		t.Fatal(err)
	}
	if len(app.SecretVariableNames()) != 0 || app.SecretVariableValue("DEPLOY_TOKEN") != "" {
		t.Fatal("secret not deleted")
	}
}

func TestTerminalSecretReferenceExpansion(t *testing.T) {
	app := newTestApp(t)
	defer app.Close()
	if err := app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	if err := app.SaveSecretVariable("TOKEN", "a b'c"); err != nil {
		t.Fatal(err)
	}
	expanded, values, err := expandTerminalSecretCommand(app, `curl -H "Authorization: {{secret.TOKEN}}"`)
	if err != nil {
		t.Fatal(err)
	}
	if expanded != `curl -H "Authorization: a b'c"` {
		t.Fatalf("expanded = %q", expanded)
	}
	if len(values) != 1 || values[0] != "a b'c" {
		t.Fatalf("mask values = %v", values)
	}
	if strings.Contains(expanded, "{{secret.") || strings.Contains(expanded, ".fletra-") || strings.Contains(expanded, "nohup") {
		t.Fatalf("direct expansion left staging syntax: %q", expanded)
	}
	escaped, _, err := expandTerminalSecretCommand(app, `echo \{{secret.TOKEN}}`)
	if err != nil || escaped != `echo {{secret.TOKEN}}` {
		t.Fatalf("escaped expansion = %q, %v", escaped, err)
	}
	if _, _, err := expandTerminalSecretCommand(app, "echo {{secret.MISSING}}"); err == nil || !strings.Contains(err.Error(), "MISSING") {
		t.Fatalf("missing secret error = %v", err)
	}
}

func TestTerminalOutputMasksSecretsAcrossChunks(t *testing.T) {
	var m secretOutputMasker
	m.add("123", "long-secret")
	if got := string(m.filter([]byte("before 12"))); got != "before " {
		t.Fatalf("first chunk = %q", got)
	}
	if got := string(m.filter([]byte("3 after"))); got != "*** after" {
		t.Fatalf("second chunk = %q", got)
	}
	if got := m.redact("echo 123 / long-secret"); got != "echo *** / ***" {
		t.Fatalf("redact = %q", got)
	}
}

func TestFlowSecretEnvironmentOnlyReferenced(t *testing.T) {
	app := newTestApp(t)
	defer app.Close()
	if err := app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	if err := app.SaveSecretVariable("USED_TOKEN", "used"); err != nil {
		t.Fatal(err)
	}
	if err := app.SaveSecretVariable("UNUSED_TOKEN", "unused"); err != nil {
		t.Fatal(err)
	}
	env := app.FlowSecretEnvironment("echo $FLETRA_SECRET_USED_TOKEN")
	if len(env) != 1 || env["FLETRA_SECRET_USED_TOKEN"] != "used" {
		t.Fatalf("env = %v", env)
	}
	body := flowSecretFileContent(env)
	if !strings.Contains(body, "export FLETRA_SECRET_USED_TOKEN='used'") {
		t.Fatalf("secret file = %q", body)
	}
	if strings.Contains(body, "unused") {
		t.Fatalf("secret file leaked unused value: %q", body)
	}
}

func TestFlowSecretEnvironmentLegacyName(t *testing.T) {
	app := newTestApp(t)
	defer app.Close()
	if err := app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	if err := app.SaveSecretVariable("LEGACY_TOKEN", "legacy"); err != nil {
		t.Fatal(err)
	}
	env := app.FlowSecretEnvironment("echo $MYSSH_SECRET_LEGACY_TOKEN")
	if env["MYSSH_SECRET_LEGACY_TOKEN"] != "legacy" {
		t.Fatalf("env = %v", env)
	}
	if _, ok := env["FLETRA_SECRET_LEGACY_TOKEN"]; !ok {
		t.Fatalf("new alias missing: %v", env)
	}
}

func TestSecretValuesAreRedactedFromLogs(t *testing.T) {
	app := newTestApp(t)
	defer app.Close()
	if err := app.SetSecretProtectionPassword("", "localpw"); err != nil {
		t.Fatal(err)
	}
	if err := app.SaveSecretVariable("DEPLOY_TOKEN", "token value"); err != nil {
		t.Fatal(err)
	}
	in := "curl -H 'Authorization: token value' ; echo token value"
	got := app.RedactSecrets(in)
	if strings.Contains(got, "token value") || !strings.Contains(got, "***") {
		t.Fatalf("redacted = %q", got)
	}
	if app.RedactSecrets("token") != "token" {
		t.Fatal("short unrelated text was redacted")
	}
}
