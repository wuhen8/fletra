package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/wuhen8/fletra/internal/auth"
)

func writeUserCertificate(t *testing.T, dir string) (keyPath, certPath string, ca ssh.PublicKey) {
	t.Helper()
	_, caPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	caSigner, err := ssh.NewSignerFromKey(caPriv)
	if err != nil {
		t.Fatal(err)
	}
	_, userPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	userSigner, err := ssh.NewSignerFromKey(userPriv)
	if err != nil {
		t.Fatal(err)
	}
	cert := &ssh.Certificate{
		CertType:        ssh.UserCert,
		Key:             userSigner.PublicKey(),
		ValidPrincipals: []string{"tester"},
		ValidAfter:      uint64(time.Now().Add(-time.Hour).Unix()),
		ValidBefore:     uint64(time.Now().Add(time.Hour).Unix()),
	}
	if err := cert.SignCert(rand.Reader, caSigner); err != nil {
		t.Fatal(err)
	}
	keyPath = filepath.Join(dir, "id_ed25519")
	block, err := ssh.MarshalPrivateKey(userPriv, "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(block), 0600); err != nil {
		t.Fatal(err)
	}
	certPath = keyPath + "-cert.pub"
	if err := os.WriteFile(certPath, ssh.MarshalAuthorizedKey(cert), 0600); err != nil {
		t.Fatal(err)
	}
	return keyPath, certPath, caSigner.PublicKey()
}

func TestLoadSignerFindsSiblingCertificate(t *testing.T) {
	keyPath, _, _ := writeUserCertificate(t, t.TempDir())
	signer, err := auth.LoadSigner(keyPath, "", "")
	if err != nil {
		t.Fatal(err)
	}
	cert, ok := signer.PublicKey().(*ssh.Certificate)
	if !ok {
		t.Fatalf("signer public key is %T, want certificate", signer.PublicKey())
	}
	if len(cert.ValidPrincipals) != 1 || cert.ValidPrincipals[0] != "tester" {
		t.Fatalf("cert principals = %v", cert.ValidPrincipals)
	}
}

func TestLoadSignerRejectsMismatchedCertificate(t *testing.T) {
	keyPath, _, _ := writeUserCertificate(t, t.TempDir())
	_, caPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	caSigner, _ := ssh.NewSignerFromKey(caPriv)
	_, otherKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	otherSigner, _ := ssh.NewSignerFromKey(otherKey)
	otherCert := &ssh.Certificate{CertType: ssh.UserCert, Key: otherSigner.PublicKey(), ValidPrincipals: []string{"other"},
		ValidAfter: uint64(time.Now().Add(-time.Hour).Unix()), ValidBefore: uint64(time.Now().Add(time.Hour).Unix())}
	if err := otherCert.SignCert(rand.Reader, caSigner); err != nil {
		t.Fatal(err)
	}
	otherData := ssh.MarshalAuthorizedKey(otherCert)
	badCert := filepath.Join(t.TempDir(), "other-cert.pub")
	if err := os.WriteFile(badCert, otherData, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.LoadSigner(keyPath, "", badCert); err == nil {
		t.Fatal("mismatched certificate should fail")
	}
}

func TestCertificateLogin(t *testing.T) {
	keyPath, _, ca := writeUserCertificate(t, t.TempDir())
	srv := startTestSSH(t, "")
	srv.authorizeCA(ca)
	app := newTestApp(t)
	host := saveHost(t, app, HostInput{
		Name: "cert", Address: "127.0.0.1", Port: srv.port(),
		Username: "tester", AuthMode: AuthKey, KeyPath: keyPath,
	})
	res := (&Sessions{app: app}).Connect(context.Background(), host.ID)
	if !res.Ok {
		t.Fatalf("certificate login failed: %s", res.Error)
	}
	if res.Auth != "key" {
		t.Fatalf("auth = %q, want key", res.Auth)
	}
}
