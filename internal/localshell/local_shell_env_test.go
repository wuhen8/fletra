package localshell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalShellEnvLoadsLoginProfile(t *testing.T) {
	home := t.TempDir()
	profile := filepath.Join(home, ".profile")
	if err := os.WriteFile(profile, []byte("export FLETRA_LOGIN_MARK=from-profile\nexport PATH=\"$HOME/fletra-bin:$PATH\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", "/usr/bin:/bin")

	env := localShellEnv("/bin/sh")
	if got, _ := envGet(env, "FLETRA_LOGIN_MARK"); got != "from-profile" {
		t.Fatalf("login profile marker = %q, env=%v", got, env)
	}
	if path, _ := envGet(env, "PATH"); !strings.Contains(path, filepath.Join(home, "fletra-bin")) {
		t.Fatalf("login profile PATH = %q", path)
	}
}

func TestLocalShellEnvKeepsSSHWrapperFirst(t *testing.T) {
	env := localShellEnv("/bin/sh",
		"FLETRA_REAL_SSH=/usr/bin/ssh",
		"FLETRA_WRAPPER_BIN=/tmp/fletra-wrapper",
	)
	path, _ := envGet(env, "PATH")
	if !strings.HasPrefix(path, "/tmp/fletra-wrapper:") {
		t.Fatalf("wrapper is not first in PATH: %q", path)
	}
	if _, ok := envGet(env, "FLETRA_WRAPPER_BIN"); ok {
		t.Fatal("FLETRA_WRAPPER_BIN should not remain in the shell environment")
	}
}

func TestMergeEnvLastValueWins(t *testing.T) {
	env := mergeEnv([]string{"PATH=/old", "A=1"}, []string{"A=2", "PATH=/new"})
	if got, _ := envGet(env, "A"); got != "2" {
		t.Fatalf("A = %q", got)
	}
	if got, _ := envGet(env, "PATH"); got != "/new" {
		t.Fatalf("PATH = %q", got)
	}
	if len(env) != 2 {
		t.Fatalf("duplicate keys survived: %v", env)
	}
}

func envValue(env []string, key string) (string, bool) {
	for _, kv := range env {
		k, v, ok := strings.Cut(kv, "=")
		if ok && k == key {
			return v, true
		}
	}
	return "", false
}

func TestLocalShellEnvForcesUTF8Locale(t *testing.T) {
	env := NormalizeEnv([]string{
		"PATH=/bin", "LANG=C", "LC_ALL=C", "LC_CTYPE=C", "TERM=dumb",
	}, "/bin/sh")
	if _, ok := envValue(env, "LC_ALL"); ok {
		t.Fatal("non-UTF-8 LC_ALL should be removed")
	}
	if v, ok := envValue(env, "LC_CTYPE"); ok {
		t.Fatalf("LC_CTYPE should not be synthesized for ssh forwarding, got %q", v)
	}
	if v, _ := envValue(env, "LANG"); v != localShellUTF8Lang() {
		t.Fatalf("LANG = %q, want %q", v, localShellUTF8Lang())
	}
	if v, _ := envValue(env, "TERM"); v != "xterm-256color" {
		t.Fatalf("TERM = %q", v)
	}
}

func TestLocalShellEnvKeepsUTF8AndDropsCTypeOverride(t *testing.T) {
	env := NormalizeEnv([]string{
		"PATH=/bin", "LANG=zh_CN.UTF-8", "LC_CTYPE=C",
	}, "/bin/sh")
	if v, ok := envValue(env, "LC_CTYPE"); ok {
		t.Fatalf("non-UTF-8 LC_CTYPE should be removed without a synthetic override, got %q", v)
	}
	if v, _ := envValue(env, "LANG"); v != "zh_CN.UTF-8" {
		t.Fatalf("LANG = %q", v)
	}
}

func TestLocalShellEnvDropsBareUTF8Alias(t *testing.T) {
	env := NormalizeEnv([]string{
		"PATH=/bin", "LANG=zh_CN.UTF-8", "LC_CTYPE=UTF-8", "LC_ALL=utf8",
	}, "/bin/sh")
	for _, key := range []string{"LC_ALL", "LC_CTYPE"} {
		if v, ok := envValue(env, key); ok {
			t.Fatalf("bare %s alias should be dropped, got %q", key, v)
		}
	}
	if v, _ := envValue(env, "LANG"); v != "zh_CN.UTF-8" {
		t.Fatalf("LANG = %q", v)
	}
}

func TestLocalShellEnvKeepsUTF8LCAll(t *testing.T) {
	env := NormalizeEnv([]string{
		"LC_ALL=en_US.UTF-8", "LC_CTYPE=C",
	}, "/bin/sh")
	if v, _ := envValue(env, "LC_ALL"); v != "en_US.UTF-8" {
		t.Fatalf("LC_ALL = %q", v)
	}
	if _, ok := envValue(env, "LC_CTYPE"); ok {
		t.Fatal("non-UTF-8 LC_CTYPE should be removed")
	}
}
