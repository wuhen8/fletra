package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestMigrateLegacyUserDataCopiesProfile(t *testing.T) {
	oldDir := t.TempDir()
	newParent := t.TempDir()
	newDir := filepath.Join(newParent, "Fletra")
	if err := os.WriteFile(filepath.Join(oldDir, "config.json"), []byte(`{"settings":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "vault.key"), []byte("key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(newDir, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := migrateLegacyUserDataFrom(oldDir, newDir); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(newDir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"settings":{}}` {
		t.Fatalf("config = %q", got)
	}
	if _, err := os.Stat(filepath.Join(newDir, "vault.key")); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(newDir, "vault.key"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("vault.key mode = %o, want 600", info.Mode().Perm())
		}
	}
}

func TestMigrateLegacyUserDataDoesNotOverwriteProfile(t *testing.T) {
	oldDir := t.TempDir()
	newDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(oldDir, "config.json"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newDir, "config.json"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := migrateLegacyUserDataFrom(oldDir, newDir); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(newDir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new" {
		t.Fatalf("config = %q, want new", got)
	}
}

func TestMigrateLegacyUserDataPreservesExistingLogs(t *testing.T) {
	oldDir := t.TempDir()
	newDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(oldDir, "config.json"), []byte("old-config"), 0o600); err != nil {
		t.Fatal(err)
	}
	logDir := filepath.Join(newDir, "logs")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(logDir, "crash.log")
	if err := os.WriteFile(logPath, []byte("new-crash"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := migrateLegacyUserDataFrom(oldDir, newDir); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(newDir, "config.json")); err != nil || string(got) != "old-config" {
		t.Fatalf("config = %q err=%v", got, err)
	}
	if got, err := os.ReadFile(logPath); err != nil || string(got) != "new-crash" {
		t.Fatalf("existing log = %q err=%v", got, err)
	}
}

func TestMigrateLegacyUserDataMissingProfile(t *testing.T) {
	newDir := t.TempDir()
	if err := migrateLegacyUserDataFrom(filepath.Join(t.TempDir(), "missing"), newDir); err != nil {
		t.Fatal(err)
	}
}
