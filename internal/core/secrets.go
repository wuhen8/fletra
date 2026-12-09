package core

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"

	"golang.org/x/crypto/pbkdf2"
)

const (
	secretVaultPrefix     = "app/secret/"
	secretEnvPrefix       = "FLETRA_SECRET_"
	legacySecretEnvPrefix = "MYSSH_SECRET_"
)

var (
	secretNamePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	secretRefPattern  = regexp.MustCompile(`\{\{\s*secret\.([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)
)

func secretVaultKey(name string) string { return secretVaultPrefix + name }

func normalizeSecretName(name string) string {
	name = strings.ToUpper(strings.TrimSpace(name))
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '_' || r == '-' || r == '.' || r == ' ':
			b.WriteByte('_')
		default:
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	for strings.Contains(out, "__") {
		out = strings.ReplaceAll(out, "__", "_")
	}
	if out == "" {
		return ""
	}
	if out[0] >= '0' && out[0] <= '9' {
		out = "S_" + out
	}
	return out
}

func secretEnvName(name string) string { return secretEnvPrefix + name }

func legacySecretEnvName(name string) string { return legacySecretEnvPrefix + name }

func hashSecretPassword(password string) (saltB64, hashB64 string, err error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", "", err
	}
	key := pbkdf2.Key([]byte(password), salt, 120000, 32, sha256.New)
	return base64.StdEncoding.EncodeToString(salt), base64.StdEncoding.EncodeToString(key), nil
}

func verifySecretPassword(settings Settings, password string) bool {
	if settings.SecretProtectSalt == "" || settings.SecretProtectHash == "" || password == "" {
		return false
	}
	salt, err := base64.StdEncoding.DecodeString(settings.SecretProtectSalt)
	if err != nil {
		return false
	}
	want, err := base64.StdEncoding.DecodeString(settings.SecretProtectHash)
	if err != nil {
		return false
	}
	got := pbkdf2.Key([]byte(password), salt, 120000, 32, sha256.New)
	return subtle.ConstantTimeCompare(got, want) == 1
}

// SetSecretProtectionPassword sets or changes the local password required to
// reveal a secret. Changing an existing password requires the old one.
func (a *App) SetSecretProtectionPassword(oldPassword, newPassword string) error {
	settings := a.Store.Settings()
	if strings.TrimSpace(newPassword) == "" {
		return errors.New(L("保护密码不能为空"))
	}
	if len(newPassword) < 6 {
		return errors.New(L("保护密码至少需要 6 位"))
	}
	if settings.SecretProtectHash != "" && !verifySecretPassword(settings, oldPassword) {
		return errors.New(L("原保护密码不正确"))
	}
	salt, hash, err := hashSecretPassword(newPassword)
	if err != nil {
		return err
	}
	settings.SecretProtectSalt = salt
	settings.SecretProtectHash = hash
	return a.Store.SetSettings(settings)
}

func (a *App) SecretProtectionEnabled() bool {
	s := a.Store.Settings()
	return s.SecretProtectSalt != "" && s.SecretProtectHash != ""
}

func (a *App) VerifySecretProtection(password string) bool {
	return verifySecretPassword(a.Store.Settings(), password)
}

// SaveSecretVariable creates or overwrites one encrypted value. The plaintext
// only lives in the vault; settings carry the name for the masked list.
func (a *App) SaveSecretVariable(name, value string) error {
	name = normalizeSecretName(name)
	if name == "" || !secretNamePattern.MatchString(name) {
		return errors.New(L("变量名需以字母开头，只能包含字母、数字和下划线"))
	}
	value = strings.TrimRight(value, "\r\n")
	if strings.TrimSpace(value) == "" {
		return errors.New(L("加密内容不能为空"))
	}
	if strings.ContainsRune(value, 0) {
		return errors.New(L("加密内容不能包含空字符"))
	}
	if !a.SecretProtectionEnabled() {
		return errors.New(L("请先设置保护密码"))
	}
	if err := a.Store.Vault().Set(secretVaultKey(name), value); err != nil {
		return err
	}
	settings := a.Store.Settings()
	found := false
	for i := range settings.SecretVariables {
		if settings.SecretVariables[i].Name == name {
			settings.SecretVariables[i].UpdatedAt = time.Now()
			found = true
			break
		}
	}
	if !found {
		settings.SecretVariables = append(settings.SecretVariables, SecretVariable{Name: name, UpdatedAt: time.Now()})
	}
	sort.Slice(settings.SecretVariables, func(i, j int) bool { return settings.SecretVariables[i].Name < settings.SecretVariables[j].Name })
	if err := a.Store.SetSettings(settings); err != nil {
		_ = a.Store.Vault().Delete(secretVaultKey(name))
		return err
	}
	return nil
}

func (a *App) DeleteSecretVariable(name string) error {
	name = normalizeSecretName(name)
	settings := a.Store.Settings()
	kept := settings.SecretVariables[:0]
	for _, item := range settings.SecretVariables {
		if item.Name != name {
			kept = append(kept, item)
		}
	}
	settings.SecretVariables = kept
	if err := a.Store.SetSettings(settings); err != nil {
		return err
	}
	return a.Store.Vault().Delete(secretVaultKey(name))
}

func (a *App) SecretVariableValue(name string) string {
	return a.Store.Vault().Get(secretVaultKey(normalizeSecretName(name)))
}

func (a *App) SecretVariableNames() []string {
	settings := a.Store.Settings()
	out := make([]string, 0, len(settings.SecretVariables))
	for _, item := range settings.SecretVariables {
		if a.Store.Vault().Has(secretVaultKey(item.Name)) {
			out = append(out, item.Name)
		}
	}
	sort.Strings(out)
	return out
}

// FlowSecretEnvironment returns only the secrets actually referenced by the
// orchestration script, mapped to their exported environment names. Values
// are written to a temporary 0600 file in the work directory, never into the
// script itself or the task log.
func (a *App) FlowSecretEnvironment(script string) map[string]string {
	out := map[string]string{}
	for _, name := range a.SecretVariableNames() {
		env := secretEnvName(name)
		legacy := legacySecretEnvName(name)
		// Word boundaries stop FLETRA_SECRET_TOKEN matching a longer
		// FLETRA_SECRET_TOKEN_2 reference.
		newRef := regexp.MustCompile(`\b` + regexp.QuoteMeta(env) + `\b`).MatchString(script)
		legacyRef := regexp.MustCompile(`\b` + regexp.QuoteMeta(legacy) + `\b`).MatchString(script)
		if !newRef && !legacyRef {
			continue
		}
		if value := a.SecretVariableValue(name); value != "" {
			out[env] = value
			if legacyRef {
				out[legacy] = value
			}
		}
	}
	return out
}

// RedactSecrets removes known encrypted values from text that is about to be
// written to a persistent log. Short values are skipped so that a one-letter
// password cannot redact unrelated output.
func (a *App) RedactSecrets(text string) string {
	if text == "" {
		return text
	}
	for _, name := range a.SecretVariableNames() {
		value := a.SecretVariableValue(name)
		if len(value) < 4 {
			continue
		}
		text = strings.ReplaceAll(text, value, "***")
	}
	return text
}

func flowSecretFileContent(env map[string]string) string {
	if len(env) == 0 {
		return ""
	}
	names := make([]string, 0, len(env))
	for name := range env {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("# Generated per run. Do not copy into results.\n")
	for _, name := range names {
		b.WriteString("export ")
		b.WriteString(name)
		b.WriteString("=")
		b.WriteString(ShellQuote(env[name]))
		b.WriteString("\n")
	}
	return b.String()
}
