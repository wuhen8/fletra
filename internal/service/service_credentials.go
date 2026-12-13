package service

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// Credentials manages the reusable login identities shown in the credential
// library. Secrets live in the vault, keyed by credential ID.
type Credentials struct {
	app *App
}

// List returns every credential, marked with whether it is the fallback.
func (c *Credentials) List() []CredentialView {
	cfg := c.app.Store.Credentials()
	def := c.app.Store.Settings().DefaultCredentialID
	out := make([]CredentialView, 0, len(cfg))
	for _, cc := range cfg {
		out = append(out, c.view(cc, def))
	}
	return out
}

func (c *Credentials) view(cc CredentialConfig, defaultID string) CredentialView {
	vault := c.app.Store.Vault()
	hasPassword := vault.Has(credentialPasswordKey(cc.ID))
	hasPassphrase := vault.Has(credentialPassphraseKey(cc.ID))
	label := credentialAuthLabel(cc.KeyPath, hasPassword)
	if cc.CertificatePath != "" {
		label += L(" + 证书")
	}
	return CredentialView{
		ID:              cc.ID,
		Name:            cc.Name,
		Username:        cc.Username,
		AuthMode:        cc.AuthMode,
		KeyPath:         cc.KeyPath,
		CertificatePath: cc.CertificatePath,
		HasPassword:     hasPassword,
		HasKey:          cc.KeyPath != "",
		HasPassphrase:   hasPassphrase,
		AuthLabel:       label,
		IsDefault:       defaultID != "" && defaultID == cc.ID,
	}
}

// Save validates and stores a credential. Secrets are only touched when the
// input marks them changed, so an edit never needs to reveal one.
func (c *Credentials) Save(in CredentialInput) (CredentialView, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return CredentialView{}, errors.New(L("请填写凭据名称"))
	}
	username := strings.TrimSpace(in.Username)
	if username == "" {
		return CredentialView{}, errors.New(L("请填写用户名"))
	}
	// A credential's name is its user-facing identifier: CSV imports match
	// by it, so it must be unique regardless of case.
	for _, cc := range c.app.Store.Credentials() {
		if cc.ID != strings.TrimSpace(in.ID) && strings.EqualFold(strings.TrimSpace(cc.Name), name) {
			return CredentialView{}, fmt.Errorf(L("凭据名称已存在：%s"), name)
		}
	}
	mode := in.AuthMode
	if mode == "" {
		mode = AuthAuto
	}
	if mode != AuthAuto && mode != AuthPassword && mode != AuthKey {
		return CredentialView{}, fmt.Errorf(L("未知的认证方式：%s"), mode)
	}
	keyPath := expandHome(strings.TrimSpace(in.KeyPath))
	certPath := expandHome(strings.TrimSpace(in.CertificatePath))
	if mode == AuthPassword {
		keyPath = ""
		certPath = ""
	}
	if keyPath != "" {
		if _, err := os.Stat(keyPath); err != nil {
			return CredentialView{}, fmt.Errorf(L("私钥文件不存在：%s"), keyPath)
		}
	}
	if certPath != "" {
		if _, err := os.Stat(certPath); err != nil {
			return CredentialView{}, fmt.Errorf(L("证书文件不存在：%s"), certPath)
		}
	}
	if mode == AuthKey && keyPath == "" {
		return CredentialView{}, errors.New(L("仅密钥登录需要选择私钥文件"))
	}
	var existing CredentialConfig
	hasExisting := false
	if strings.TrimSpace(in.ID) != "" {
		var ok bool
		existing, ok = c.app.Store.Credential(in.ID)
		hasExisting = ok
	}
	id := strings.TrimSpace(in.ID)
	if !hasExisting {
		// Never trust a caller-supplied ID for a new record. Reusing an ID
		// that was deleted (but whose vault cleanup failed) could resurrect
		// an old password under a new credential.
		id = newCredentialID()
	}
	vault := c.app.Store.Vault()
	hasPassword := hasExisting && vault.Has(credentialPasswordKey(id))
	hasKey := keyPath != ""
	if in.PasswordChanged {
		// Marking the field changed with an empty value means clear, not
		// "keep the old password". The vault no longer has a usable secret
		// either way, and validation below must see that.
		hasPassword = strings.TrimSpace(in.Password) != ""
	}
	if in.ClearPassword {
		hasPassword = false
	}
	if mode == AuthKey {
		hasPassword = false
	}
	if mode == AuthPassword && !hasPassword {
		return CredentialView{}, errors.New(L("仅密码登录需要填写密码"))
	}
	if mode != AuthKey && mode != AuthPassword && !hasPassword && !hasKey {
		return CredentialView{}, errors.New(L("请至少填写密码或选择私钥"))
	}
	now := time.Now()
	created := now
	if hasExisting {
		created = existing.CreatedAt
	}
	cc := CredentialConfig{
		ID:              id,
		Name:            name,
		Username:        username,
		AuthMode:        mode,
		KeyPath:         keyPath,
		CertificatePath: certPath,
		CreatedAt:       created,
		UpdatedAt:       now,
	}
	secretKeys := []string{credentialPasswordKey(id), credentialPassphraseKey(id)}
	oldSecrets := make(map[string]string, len(secretKeys))
	for _, key := range secretKeys {
		oldSecrets[key] = vault.Get(key)
	}
	if err := c.app.Store.UpsertCredential(cc); err != nil {
		return CredentialView{}, err
	}
	// Config and vault are separate files. Keep the previous credential and
	// secret values so a vault write failure cannot leave config.json
	// pointing at a credential whose password was never saved.
	rollback := func(cause error) (CredentialView, error) {
		if hasExisting {
			_ = c.app.Store.UpsertCredential(existing)
		} else {
			_ = c.app.Store.DeleteCredential(id)
		}
		for key, value := range oldSecrets {
			_ = vault.Set(key, value)
		}
		return CredentialView{}, cause
	}
	if in.ClearPassword {
		if err := vault.Delete(credentialPasswordKey(id)); err != nil {
			return rollback(err)
		}
	} else if in.PasswordChanged {
		// Validation treats an all-whitespace password as empty. Store the
		// same semantics, otherwise the credential passes validation with a
		// key but leaves an unusable blank password behind.
		if strings.TrimSpace(in.Password) == "" {
			if err := vault.Delete(credentialPasswordKey(id)); err != nil {
				return rollback(err)
			}
		} else if err := vault.Set(credentialPasswordKey(id), in.Password); err != nil {
			return rollback(err)
		}
	}
	if in.ClearPassphrase {
		if err := vault.Delete(credentialPassphraseKey(id)); err != nil {
			return rollback(err)
		}
	} else if in.PassphraseChanged {
		if strings.TrimSpace(in.Passphrase) == "" {
			if err := vault.Delete(credentialPassphraseKey(id)); err != nil {
				return rollback(err)
			}
		} else if err := vault.Set(credentialPassphraseKey(id), in.Passphrase); err != nil {
			return rollback(err)
		}
	}
	// A credential stores exactly one authentication method; drop secrets that
	// belong to the method that was not selected.
	if mode == AuthKey {
		if err := vault.Delete(credentialPasswordKey(id)); err != nil {
			return rollback(err)
		}
	}
	if mode == AuthPassword {
		if err := vault.Delete(credentialPassphraseKey(id)); err != nil {
			return rollback(err)
		}
	}
	// Every host that points here may now authenticate differently.
	c.app.Hub.DisconnectAll()
	return c.view(cc, c.app.Store.Settings().DefaultCredentialID), nil
}

// Remove deletes a credential and detaches the hosts that referenced it.
func (c *Credentials) Remove(id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New(L("凭据不存在"))
	}
	if err := c.app.Store.DeleteCredential(id); err != nil {
		return err
	}
	c.app.Hub.DisconnectAll()
	return nil
}

// SetDefault picks the fallback credential for hosts that do not choose one.
// An empty ID means no fallback.
func (c *Credentials) SetDefault(id string) error {
	if err := c.app.Store.SetDefaultCredential(strings.TrimSpace(id)); err != nil {
		return err
	}
	c.app.Hub.DisconnectAll()
	return nil
}

func credentialAuthLabel(keyPath string, hasPassword bool) string {
	parts := []string{}
	if hasPassword {
		parts = append(parts, L("密码"))
	}
	if keyPath != "" {
		parts = append(parts, L("密钥"))
	}
	if len(parts) == 0 {
		return L("未配置")
	}
	return strings.Join(parts, " + ")
}
