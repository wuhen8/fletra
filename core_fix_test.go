package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/wuhen8/fletra/internal/atomicfile"
)

func TestWriteLocalAtomicKeepsExistingOnFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.txt")
	if err := os.WriteFile(path, []byte("old-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := atomicfile.WriteLocal(path, 0o644, func(f *os.File) error {
		if _, err := f.Write([]byte("partial")); err != nil {
			return err
		}
		return errors.New("simulated transfer failure")
	})
	if err == nil {
		t.Fatal("expected failure")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "old-content" {
		t.Fatalf("original file was modified: %q", data)
	}
	matches, err := filepath.Glob(filepath.Join(dir, ".config.txt.fletra-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("temporary files left behind: %v", matches)
	}
}

func TestWriteLocalAtomicReplacesOnSuccess(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "download.txt")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := atomicfile.WriteLocal(path, 0o640, func(f *os.File) error {
		_, err := f.Write([]byte("new"))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new" {
		t.Fatalf("content = %q", data)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}
}

func TestConnectionRedialRebuildsKeepAlive(t *testing.T) {
	srv := startTestSSH(t, "pw")
	app := newTestApp(t)
	defer app.Close()
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	host := saveHost(t, app, HostInput{Name: "redial", Address: "127.0.0.1", Port: srv.port()})
	conn, err := app.hub.Ensure(context.Background(), host.ID)
	if err != nil {
		t.Fatal(err)
	}
	conn.mu.Lock()
	first := conn.kaStop
	conn.mu.Unlock()
	conn.close()
	conn.mu.Lock()
	if conn.kaStop != nil {
		t.Fatal("keepalive channel was not cleared by close")
	}
	conn.mu.Unlock()

	conn, err = app.hub.Ensure(context.Background(), host.ID)
	if err != nil {
		t.Fatal(err)
	}
	conn.mu.Lock()
	second := conn.kaStop
	conn.mu.Unlock()
	if second == nil {
		t.Fatal("redial did not create a keepalive channel")
	}
	if second == first {
		t.Fatal("redial reused the closed keepalive channel")
	}
}

func TestUploadFailureKeepsExistingRemoteFile(t *testing.T) {
	srv := startTestSSH(t, "pw")
	srv.readOnlySFTP = true
	app := newTestApp(t)
	defer app.Close()
	saveTestDefaultCredential(t, app, testDefaultCredentialInput{Username: "tester", Password: "pw", PasswordChanged: true})
	host := saveHost(t, app, HostInput{Name: "upload-preserve", Address: "127.0.0.1", Port: srv.port()})
	target := filepath.Join(srv.root, "keep.txt")
	if err := os.WriteFile(target, []byte("old-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	local := filepath.Join(t.TempDir(), "keep.txt")
	if err := os.WriteFile(local, []byte("new-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Files{app: app}).UploadPaths(context.Background(), host.ID, ".", []string{local}); err == nil {
		t.Fatal("read-only upload unexpectedly succeeded")
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "old-content" {
		t.Fatalf("failed upload changed the remote original: %q", data)
	}
}
