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
	if id == "" {
		id = newCredentialID()
	}
	vault := c.app.Store.Vault()
	hasPassword := vault.Has(credentialPasswordKey(id))
	hasKey := keyPath != ""
	if hasExisting {
		hasPassword = vault.Has(credentialPasswordKey(id))
		hasKey = keyPath != ""
	} else {
		hasPassword = false
	}
	if in.PasswordChanged && strings.TrimSpace(in.Password) != "" {
		hasPassword = true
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
	if err := c.app.Store.UpsertCredential(cc); err != nil {
		return CredentialView{}, err
	}
	if in.ClearPassword {
		if err := vault.Delete(credentialPasswordKey(id)); err != nil {
			return CredentialView{}, err
		}
	} else if in.PasswordChanged {
		if err := vault.Set(credentialPasswordKey(id), in.Password); err != nil {
			return CredentialView{}, err
		}
	}
	if in.ClearPassphrase {
		if err := vault.Delete(credentialPassphraseKey(id)); err != nil {
			return CredentialView{}, err
		}
	} else if in.PassphraseChanged {
		if err := vault.Set(credentialPassphraseKey(id), in.Passphrase); err != nil {
			return CredentialView{}, err
		}
	}
	// A credential stores exactly one authentication method; drop secrets that
	// belong to the method that was not selected.
	if mode == AuthKey {
		_ = vault.Delete(credentialPasswordKey(id))
	}
	if mode == AuthPassword {
		_ = vault.Delete(credentialPassphraseKey(id))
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
