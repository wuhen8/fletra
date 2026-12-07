package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHostUsesSelectedCredential(t *testing.T) {
	srv := startTestSSH(t, "s3cret")
	app := newTestApp(t)
	cred, err := (&Credentials{app: app}).Save(CredentialInput{
		Name: "deploy", Username: "tester", AuthMode: AuthPassword,
		Password: "s3cret", PasswordChanged: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	host := saveHost(t, app, HostInput{
		Name: "cred-host", Address: "127.0.0.1", Port: srv.port(),
		Username: "ignored", AuthMode: AuthPassword, CredentialID: cred.ID,
	})
	res := (&Sessions{app: app}).Connect(context.Background(), host.ID)
	if !res.Ok {
		t.Fatalf("credential login failed: %s", res.Error)
	}
	if res.Auth != "password" || res.AuthSource != "credential" {
		t.Fatalf("auth = %s/%s, want password/credential", res.Auth, res.AuthSource)
	}
	got, err := (&Hosts{app: app}).Get(host.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Username != "tester" || got.CredentialID != cred.ID || got.CredentialName != "deploy" {
		t.Fatalf("summary = %+v", got)
	}
	if got.StoredUsername != "ignored" {
		t.Fatalf("stored username = %q", got.StoredUsername)
	}
}

func TestCredentialAuthModeIsExclusive(t *testing.T) {
	app := newTestApp(t)
	keyPath := filepath.Join(t.TempDir(), "id_ed25519")
	if err := os.WriteFile(keyPath, []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}
	cred, err := (&Credentials{app: app}).Save(CredentialInput{
		Name: "exclusive", Username: "deploy", AuthMode: AuthKey,
		KeyPath: keyPath, Passphrase: "key-pass", PassphraseChanged: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !cred.HasKey || cred.HasPassword {
		t.Fatalf("key credential = %+v", cred)
	}
	cred, err = (&Credentials{app: app}).Save(CredentialInput{
		ID: cred.ID, Name: "exclusive", Username: "deploy", AuthMode: AuthPassword,
		Password: "login-pass", PasswordChanged: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if cred.HasKey || cred.KeyPath != "" || !cred.HasPassword || cred.HasPassphrase {
		t.Fatalf("password credential retained key material: %+v", cred)
	}
}

func TestCredentialNameIsUnique(t *testing.T) {
	app := newTestApp(t)
	if _, err := (&Credentials{app: app}).Save(CredentialInput{
		Name: "prod", Username: "deploy", AuthMode: AuthPassword,
		Password: "one", PasswordChanged: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Credentials{app: app}).Save(CredentialInput{
		Name: "PROD", Username: "other", AuthMode: AuthPassword,
		Password: "two", PasswordChanged: true,
	}); err == nil || !strings.Contains(err.Error(), "已存在") {
		t.Fatalf("duplicate credential name err = %v", err)
	}
}

func TestDeleteCredentialDetachesHosts(t *testing.T) {
	app := newTestApp(t)
	cred, err := (&Credentials{app: app}).Save(CredentialInput{
		Name: "temp", Username: "tester", AuthMode: AuthPassword,
		Password: "pw", PasswordChanged: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	host := saveHost(t, app, HostInput{Name: "h", Address: "127.0.0.1", Port: 22, CredentialID: cred.ID})
	if err := (&Credentials{app: app}).Remove(cred.ID); err != nil {
		t.Fatal(err)
	}
	got, err := (&Hosts{app: app}).Get(host.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.CredentialID != "" {
		t.Fatalf("host still points at deleted credential: %+v", got)
	}
}
