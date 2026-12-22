package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/wuhen8/fletra/internal/model"
)

func TestDeleteHostClearsEverySecret(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	h := model.HostConfig{ID: "host-1", Name: "web", Address: "10.0.0.1", Port: 22, Protocol: model.ProtocolSSH}
	if err := s.UpsertHost(h); err != nil {
		t.Fatal(err)
	}
	keys := []string{
		HostPasswordKey(h.ID),
		HostPassphraseKey(h.ID),
		HostRootPasswordKey(h.ID),
		HostProxyPasswordKey(h.ID),
	}
	for _, key := range keys {
		if err := s.Vault().Set(key, "secret-"+key); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DeleteHost(h.ID); err != nil {
		t.Fatal(err)
	}
	for _, key := range keys {
		if got := s.Vault().Get(key); got != "" {
			t.Fatalf("secret %s survived host removal: %q", key, got)
		}
	}
}

func TestVaultSetRollsBackWhenDiskWriteFails(t *testing.T) {
	dir := t.TempDir()
	v, err := openVault(filepath.Join(dir, "vault.bin"), filepath.Join(dir, "vault.key"))
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Set("key", "old"); err != nil {
		t.Fatal(err)
	}

	// Renaming the temporary file over an existing directory fails. That is
	// enough to exercise the in-memory rollback path without depending on
	// filesystem permissions (tests may run as root).
	badPath := filepath.Join(dir, "bad-vault")
	if err := os.Mkdir(badPath, 0o700); err != nil {
		t.Fatal(err)
	}
	v.path = badPath

	if err := v.Set("key", "new"); err == nil {
		t.Fatal("expected the vault save to fail")
	}
	if got := v.Get("key"); got != "old" {
		t.Fatalf("failed write changed the in-memory value: %q", got)
	}
	if err := v.Set("other", "value"); err == nil {
		t.Fatal("expected the vault save to fail")
	}
	if got := v.Get("other"); got != "" {
		t.Fatalf("failed write added an in-memory value: %q", got)
	}
}

func TestVaultKeyPermissionsAreRepaired(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not expose Unix mode bits")
	}
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "vault.key")
	if _, err := loadOrCreateKey(keyPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(keyPath, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadOrCreateKey(keyPath); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("vault.key mode = %o, want 600", perm)
	}
}

func TestVaultInvalidKeyIsNotOverwritten(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "vault.key")
	invalid := []byte("short")
	if err := os.WriteFile(keyPath, invalid, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadOrCreateKey(keyPath); err == nil {
		t.Fatal("expected an invalid existing key to be rejected")
	}
	got, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(invalid) {
		t.Fatalf("invalid key was overwritten: %q", got)
	}
}

func TestMissingVaultKeyIsNotRegenerated(t *testing.T) {
	dir := t.TempDir()
	v, err := openVault(filepath.Join(dir, "vault.bin"), filepath.Join(dir, "vault.key"))
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Set("key", "secret"); err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(dir, "vault.key")
	if err := os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(dir); err == nil {
		t.Fatal("expected OpenStore to reject a vault with a missing key")
	}
	if _, err := os.Stat(keyPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing key was silently recreated: %v", err)
	}
}

func TestLoadPrunesOrphanedSecrets(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertHost(model.HostConfig{ID: "h1", Name: "web", Address: "10.0.0.1", Port: 22, Protocol: model.ProtocolSSH}); err != nil {
		t.Fatal(err)
	}
	if err := s.Vault().Set(HostPasswordKey("h1"), "kept"); err != nil {
		t.Fatal(err)
	}
	if err := s.Vault().Set(HostPasswordKey("gone"), "orphan"); err != nil {
		t.Fatal(err)
	}
	if err := s.Vault().Set(MQTTPasswordKey(), "mqtt"); err != nil {
		t.Fatal(err)
	}
	s2, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := s2.Vault().Get(HostPasswordKey("h1")); got != "kept" {
		t.Fatalf("live host secret was pruned: %q", got)
	}
	if got := s2.Vault().Get(HostPasswordKey("gone")); got != "" {
		t.Fatalf("orphan host secret survived: %q", got)
	}
	if got := s2.Vault().Get(MQTTPasswordKey()); got != "mqtt" {
		t.Fatalf("unrelated secret was pruned: %q", got)
	}
}

func TestLoadPersistsDerivedGroups(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertHost(model.HostConfig{ID: "h1", Name: "web", Address: "10.0.0.1", Port: 22, Protocol: model.ProtocolSSH, Group: "web"}); err != nil {
		t.Fatal(err)
	}
	// Remove the managed list and force a reload; the group must be derived
	// and written back, not only held in memory.
	s.cfg.Groups = nil
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	s2, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, g := range s2.Groups() {
		if g == "web" {
			found = true
		}
	}
	if !found {
		t.Fatalf("derived group was not persisted: %+v", s2.Groups())
	}
}

func TestLoadPersistsNormalizedGroups(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.cfg.Groups = []string{"zeta", "alpha", "alpha"}
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg model.Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	want := []string{"alpha", "ssh_config", "zeta"}
	if !slices.Equal(cfg.Groups, want) {
		t.Fatalf("groups persisted as %v, want %v", cfg.Groups, want)
	}
}
