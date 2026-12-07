package auth

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync/atomic"

	"golang.org/x/crypto/ssh"

	"github.com/wuhen8/fletra/internal/i18n"
	"github.com/wuhen8/fletra/internal/model"
	storepkg "github.com/wuhen8/fletra/internal/store"
)

// Plan is how a host will be authenticated.
type Plan struct {
	Username       string
	Methods        []ssh.AuthMethod
	KeyUsed        *atomic.Bool
	KeySource      string
	PasswordSource string
	Password       bool
	Key            bool
	Warning        string
}

type Resolved struct {
	Mode           string
	Username       string
	KeyPath        string
	KeySource      string
	Certificate    string
	Password       string
	PasswordSource string
	Passphrase     string
	CredentialID   string
	CredentialName string
}

func Resolve(store *storepkg.Store, host model.HostConfig) Resolved {
	vault := store.Vault()
	r := Resolved{Mode: host.AuthMode}
	if r.Mode == "" {
		r.Mode = model.AuthAuto
	}
	if host.CredentialID != "" {
		if cred, ok := store.Credential(host.CredentialID); ok {
			r.Mode = cred.AuthMode
			if r.Mode == "" {
				r.Mode = model.AuthAuto
			}
			r.Username = cred.Username
			r.CredentialID = cred.ID
			r.CredentialName = cred.Name
			if r.Mode != model.AuthPassword {
				r.KeyPath = cred.KeyPath
				if r.KeyPath != "" {
					r.KeySource = "credential"
				}
				r.Certificate = cred.CertificatePath
				r.Passphrase = vault.Get(storepkg.CredentialPassphraseKey(cred.ID))
			}
			if r.Mode != model.AuthKey {
				r.Password = vault.Get(storepkg.CredentialPasswordKey(cred.ID))
				if r.Password != "" {
					r.PasswordSource = "credential"
				}
			}
			return r
		}
	}
	// A host may still use its own fields. Empty ones fall back to the
	// chosen default credential in the credential library.
	var defCred model.CredentialConfig
	hasDefCred := false
	if id := store.Settings().DefaultCredentialID; id != "" {
		defCred, hasDefCred = store.Credential(id)
	}
	r.Username = host.Username
	if r.Username == "" && hasDefCred {
		r.Username = defCred.Username
	}
	if r.Mode != model.AuthPassword {
		r.KeyPath = host.KeyPath
		if r.KeyPath != "" {
			r.KeySource = "host"
		} else if hasDefCred && defCred.KeyPath != "" {
			r.KeyPath = defCred.KeyPath
			r.KeySource = "credential"
			r.CredentialID = defCred.ID
			r.CredentialName = defCred.Name
		}
		if host.CertificatePath != "" {
			r.Certificate = host.CertificatePath
		} else if hasDefCred && r.CredentialID != "" {
			r.Certificate = defCred.CertificatePath
		}
	}
	if r.Mode != model.AuthKey {
		r.Password = vault.Get(storepkg.HostPasswordKey(host.ID))
		if r.Password != "" {
			r.PasswordSource = "host"
		} else if p := store.TempPassword(host.ID); p != "" {
			r.Password = p
			r.PasswordSource = "temp"
		} else if hasDefCred && defCred.AuthMode != model.AuthKey {
			r.Password = vault.Get(storepkg.CredentialPasswordKey(defCred.ID))
			if r.Password != "" {
				r.PasswordSource = "credential"
			}
		}
	}
	if r.Mode != model.AuthPassword {
		r.Passphrase = vault.Get(storepkg.HostPassphraseKey(host.ID))
		if r.Passphrase == "" {
			r.Passphrase = store.TempPassphrase(host.ID)
		}
		if r.Passphrase == "" && hasDefCred && r.CredentialID != "" {
			r.Passphrase = vault.Get(storepkg.CredentialPassphraseKey(defCred.ID))
		}
	}
	return r
}

// Summary describes the effective credentials of a host for the
// list, without exposing secrets.
func Summary(store *storepkg.Store, host model.HostConfig) (label, keySource, passwordSource, credentialID, credentialName string, hasKey, hasPassword bool) {
	r := Resolve(store, host)
	hasKey = r.KeyPath != ""
	hasPassword = r.Password != ""
	credentialID = r.CredentialID
	credentialName = r.CredentialName
	parts := []string{}
	if hasKey {
		parts = append(parts, i18n.L("密钥 · ")+sourceLabel(r.KeySource))
	}
	if hasPassword {
		parts = append(parts, i18n.L("密码 · ")+sourceLabel(r.PasswordSource))
	}
	if len(parts) == 0 {
		label = i18n.L("未配置凭据")
	} else {
		label = strings.Join(parts, " + ")
	}
	return
}

func sourceLabel(source string) string {
	switch source {
	case "host":
		return i18n.L("主机")
	case "batch":
		return i18n.L("本次")
	case "credential":
		return i18n.L("凭据")
	default:
		return i18n.L("默认")
	}
}

func DefaultCredentialUsername(store *storepkg.Store) string {
	id := store.Settings().DefaultCredentialID
	if id == "" {
		return ""
	}
	if cred, ok := store.Credential(id); ok {
		return cred.Username
	}
	return ""
}

// Override is a one-off authentication choice for a batch login. It is
// never persisted; an empty Mode keeps the host's own setting, and an empty
// Password keeps the saved or default password.
type Override struct {
	Mode     string
	Username string
	Password string
	KeyPath  string
}

func BuildPlan(store *storepkg.Store, host model.HostConfig) (*Plan, error) {
	return BuildPlanOverride(store, host, nil)
}

func BuildPlanOverride(store *storepkg.Store, host model.HostConfig, override *Override) (*Plan, error) {
	if override != nil && override.Mode != "" {
		host.AuthMode = override.Mode
	}
	if override != nil && override.KeyPath != "" {
		host.KeyPath = override.KeyPath
	}
	r := Resolve(store, host)
	keyPath, keySource, password, passwordSource, passphrase, username := r.KeyPath, r.KeySource, r.Password, r.PasswordSource, r.Passphrase, r.Username
	if override != nil && override.Password != "" {
		password, passwordSource = override.Password, "batch"
	}
	if override != nil && override.Username != "" {
		username = override.Username
	}
	mode := r.Mode
	if username == "" {
		return nil, errors.New(i18n.L("未设置用户名：请为主机填写用户名，或在默认凭据中设置"))
	}
	plan := &Plan{
		Username:       username,
		KeyUsed:        &atomic.Bool{},
		KeySource:      keySource,
		PasswordSource: passwordSource,
		Password:       password != "" && mode != model.AuthKey,
	}
	if keyPath != "" && mode != model.AuthPassword {
		signer, err := LoadSigner(keyPath, passphrase, r.Certificate)
		if err != nil {
			if len(plan.Methods) == 0 && (mode == model.AuthKey || password == "") {
				return nil, err
			}
			plan.Warning = i18n.L("私钥不可用，已改用其他凭据：") + err.Error()
		} else {
			plan.Key = true
			plan.Methods = append(plan.Methods, ssh.PublicKeys(wrapUsedSigner(signer, plan.KeyUsed)))
		}
	}
	if password != "" && mode != model.AuthKey {
		plan.Methods = append(plan.Methods, ssh.Password(password), keyboardInteractive(password))
	}
	if len(plan.Methods) == 0 {
		if mode == model.AuthKey {
			return nil, errors.New(i18n.L("该主机使用密钥登录，但没有可用的私钥：请选择私钥，或在默认凭据中设置"))
		}
		if mode == model.AuthPassword {
			return nil, errors.New(i18n.L("该主机使用密码登录，但没有可用的密码：请填写密码，或在默认凭据中设置"))
		}
		return nil, errors.New(i18n.L("没有可用的凭据：请为主机设置密码或私钥，或在默认凭据中设置"))
	}
	return plan, nil
}

func keyboardInteractive(password string) ssh.AuthMethod {
	return ssh.KeyboardInteractive(func(name, instruction string, questions []string, echos []bool) ([]string, error) {
		answers := make([]string, len(questions))
		for i := range answers {
			answers[i] = password
		}
		return answers, nil
	})
}

// usedSigner records that the server accepted a public key, so the app can
// tell which method logged in. Keep AlgorithmSigner intact: wrapping an RSA
// key in a plain ssh.Signer makes x/crypto fall back to legacy ssh-rsa, which
// modern servers reject even though ssh(1) logs in with rsa-sha2.
type usedSigner struct {
	ssh.Signer
	used *atomic.Bool
}

func (s usedSigner) Sign(rand io.Reader, data []byte) (*ssh.Signature, error) {
	s.used.Store(true)
	return s.Signer.Sign(rand, data)
}

type usedAlgorithmSigner struct {
	ssh.AlgorithmSigner
	used *atomic.Bool
}

func (s usedAlgorithmSigner) Sign(rand io.Reader, data []byte) (*ssh.Signature, error) {
	s.used.Store(true)
	return s.AlgorithmSigner.Sign(rand, data)
}

func (s usedAlgorithmSigner) SignWithAlgorithm(rand io.Reader, data []byte, algorithm string) (*ssh.Signature, error) {
	s.used.Store(true)
	return s.AlgorithmSigner.SignWithAlgorithm(rand, data, algorithm)
}

func wrapUsedSigner(signer ssh.Signer, used *atomic.Bool) ssh.Signer {
	if algorithmSigner, ok := signer.(ssh.AlgorithmSigner); ok {
		return usedAlgorithmSigner{AlgorithmSigner: algorithmSigner, used: used}
	}
	return usedSigner{Signer: signer, used: used}
}

func LoadSigner(path, passphrase, certificatePath string) (ssh.Signer, error) {
	path = storepkg.ExpandHome(path)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf(i18n.L("读取私钥 %s 失败：%w"), path, err)
	}
	var signer ssh.Signer
	var parseErr error
	if passphrase != "" {
		signer, parseErr = ssh.ParsePrivateKeyWithPassphrase(data, []byte(passphrase))
		if parseErr == nil {
			return withCertificate(signer, path, certificatePath)
		}
		// The key may be unencrypted, or the passphrase belongs to another
		// key: try it as it is before giving up.
		if plain, plainErr := ssh.ParsePrivateKey(data); plainErr == nil {
			return withCertificate(plain, path, certificatePath)
		}
		return nil, fmt.Errorf(i18n.L("解密私钥 %s 失败：口令不正确？"), path)
	}
	signer, parseErr = ssh.ParsePrivateKey(data)
	if parseErr == nil {
		return withCertificate(signer, path, certificatePath)
	}
	var missing *ssh.PassphraseMissingError
	if errors.As(parseErr, &missing) {
		return nil, fmt.Errorf(i18n.L("私钥 %s 已加密，需要口令：请在主机或默认凭据中填写密钥口令"), path)
	}
	return nil, fmt.Errorf(i18n.L("无法解析私钥 %s：%w"), path, parseErr)
}

// withCertificate wraps a private key as an OpenSSH certificate signer when a
// certificate is configured or a sibling "<key>-cert.pub" exists. This is
// what makes a CA-signed SSH certificate work exactly like ssh(1).
func withCertificate(signer ssh.Signer, keyPath, certificatePath string) (ssh.Signer, error) {
	certificatePath = storepkg.ExpandHome(strings.TrimSpace(certificatePath))
	if certificatePath == "" {
		candidate := keyPath + "-cert.pub"
		if _, err := os.Stat(candidate); err == nil {
			certificatePath = candidate
		}
	}
	if certificatePath == "" {
		return signer, nil
	}
	data, err := os.ReadFile(certificatePath)
	if err != nil {
		return nil, fmt.Errorf(i18n.L("读取 SSH 证书 %s 失败：%w"), certificatePath, err)
	}
	pub, _, _, _, err := ssh.ParseAuthorizedKey(data)
	if err != nil {
		return nil, fmt.Errorf(i18n.L("解析 SSH 证书 %s 失败：%w"), certificatePath, err)
	}
	cert, ok := pub.(*ssh.Certificate)
	if !ok {
		return nil, fmt.Errorf(i18n.L("%s 不是 OpenSSH 证书"), certificatePath)
	}
	if !bytes.Equal(cert.Key.Marshal(), signer.PublicKey().Marshal()) {
		return nil, fmt.Errorf(i18n.L("证书 %s 与私钥 %s 不匹配"), certificatePath, keyPath)
	}
	certSigner, err := ssh.NewCertSigner(cert, signer)
	if err != nil {
		return nil, fmt.Errorf(i18n.L("加载 SSH 证书失败：%w"), err)
	}
	return certSigner, nil
}
