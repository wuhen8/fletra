package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync/atomic"

	"golang.org/x/crypto/ssh"
)

// authPlan is how a host will be authenticated.
type authPlan struct {
	username       string
	methods        []ssh.AuthMethod
	keyUsed        *atomic.Bool
	keySource      string
	passwordSource string
	password       bool
	key            bool
	warning        string
}

type resolvedAuth struct {
	mode           string
	username       string
	keyPath        string
	keySource      string
	certificate    string
	password       string
	passwordSource string
	passphrase     string
	credentialID   string
	credentialName string
}

func resolveHost(store *Store, host HostConfig) resolvedAuth {
	vault := store.Vault()
	r := resolvedAuth{mode: host.AuthMode}
	if r.mode == "" {
		r.mode = AuthAuto
	}
	if host.CredentialID != "" {
		if cred, ok := store.Credential(host.CredentialID); ok {
			r.mode = cred.AuthMode
			if r.mode == "" {
				r.mode = AuthAuto
			}
			r.username = cred.Username
			r.credentialID = cred.ID
			r.credentialName = cred.Name
			if r.mode != AuthPassword {
				r.keyPath = cred.KeyPath
				if r.keyPath != "" {
					r.keySource = "credential"
				}
				r.certificate = cred.CertificatePath
				r.passphrase = vault.Get(credentialPassphraseKey(cred.ID))
			}
			if r.mode != AuthKey {
				r.password = vault.Get(credentialPasswordKey(cred.ID))
				if r.password != "" {
					r.passwordSource = "credential"
				}
			}
			return r
		}
	}
	// A host may still use its own fields. Empty ones fall back to the
	// chosen default credential in the credential library.
	var defCred CredentialConfig
	hasDefCred := false
	if id := store.Settings().DefaultCredentialID; id != "" {
		defCred, hasDefCred = store.Credential(id)
	}
	r.username = host.Username
	if r.username == "" && hasDefCred {
		r.username = defCred.Username
	}
	if r.mode != AuthPassword {
		r.keyPath = host.KeyPath
		if r.keyPath != "" {
			r.keySource = "host"
		} else if hasDefCred && defCred.KeyPath != "" {
			r.keyPath = defCred.KeyPath
			r.keySource = "credential"
			r.credentialID = defCred.ID
			r.credentialName = defCred.Name
		}
		if host.CertificatePath != "" {
			r.certificate = host.CertificatePath
		} else if hasDefCred && r.credentialID != "" {
			r.certificate = defCred.CertificatePath
		}
	}
	if r.mode != AuthKey {
		r.password = vault.Get(hostPasswordKey(host.ID))
		if r.password != "" {
			r.passwordSource = "host"
		} else if p := store.TempPassword(host.ID); p != "" {
			r.password = p
			r.passwordSource = "temp"
		} else if hasDefCred && defCred.AuthMode != AuthKey {
			r.password = vault.Get(credentialPasswordKey(defCred.ID))
			if r.password != "" {
				r.passwordSource = "credential"
			}
		}
	}
	if r.mode != AuthPassword {
		r.passphrase = vault.Get(hostPassphraseKey(host.ID))
		if r.passphrase == "" {
			r.passphrase = store.TempPassphrase(host.ID)
		}
		if r.passphrase == "" && hasDefCred && r.credentialID != "" {
			r.passphrase = vault.Get(credentialPassphraseKey(defCred.ID))
		}
	}
	return r
}

// credentialSummary describes the effective credentials of a host for the
// list, without exposing secrets.
func credentialSummary(store *Store, host HostConfig) (label, keySource, passwordSource, credentialID, credentialName string, hasKey, hasPassword bool) {
	r := resolveHost(store, host)
	hasKey = r.keyPath != ""
	hasPassword = r.password != ""
	credentialID = r.credentialID
	credentialName = r.credentialName
	parts := []string{}
	if hasKey {
		parts = append(parts, L("密钥 · ")+sourceLabel(r.keySource))
	}
	if hasPassword {
		parts = append(parts, L("密码 · ")+sourceLabel(r.passwordSource))
	}
	if len(parts) == 0 {
		label = L("未配置凭据")
	} else {
		label = strings.Join(parts, " + ")
	}
	return
}

func sourceLabel(source string) string {
	switch source {
	case "host":
		return L("主机")
	case "batch":
		return L("本次")
	case "credential":
		return L("凭据")
	default:
		return L("默认")
	}
}

func defaultCredentialUsername(store *Store) string {
	id := store.Settings().DefaultCredentialID
	if id == "" {
		return ""
	}
	if cred, ok := store.Credential(id); ok {
		return cred.Username
	}
	return ""
}

// AuthOverride is a one-off authentication choice for a batch login. It is
// never persisted; an empty Mode keeps the host's own setting, and an empty
// Password keeps the saved or default password.
type AuthOverride struct {
	Mode     string
	Username string
	Password string
	KeyPath  string
}

func buildAuthPlan(store *Store, host HostConfig) (*authPlan, error) {
	return buildAuthPlanOverride(store, host, nil)
}

func buildAuthPlanOverride(store *Store, host HostConfig, override *AuthOverride) (*authPlan, error) {
	if override != nil && override.Mode != "" {
		host.AuthMode = override.Mode
	}
	if override != nil && override.KeyPath != "" {
		host.KeyPath = override.KeyPath
	}
	r := resolveHost(store, host)
	keyPath, keySource, password, passwordSource, passphrase, username := r.keyPath, r.keySource, r.password, r.passwordSource, r.passphrase, r.username
	if override != nil && override.Password != "" {
		password, passwordSource = override.Password, "batch"
	}
	if override != nil && override.Username != "" {
		username = override.Username
	}
	mode := r.mode
	if username == "" {
		return nil, errors.New(L("未设置用户名：请为主机填写用户名，或在默认凭据中设置"))
	}
	plan := &authPlan{
		username:       username,
		keyUsed:        &atomic.Bool{},
		keySource:      keySource,
		passwordSource: passwordSource,
		password:       password != "" && mode != AuthKey,
	}
	if keyPath != "" && mode != AuthPassword {
		signer, err := loadSigner(keyPath, passphrase, r.certificate)
		if err != nil {
			if len(plan.methods) == 0 && (mode == AuthKey || password == "") {
				return nil, err
			}
			plan.warning = L("私钥不可用，已改用其他凭据：") + err.Error()
		} else {
			plan.key = true
			plan.methods = append(plan.methods, ssh.PublicKeys(wrapUsedSigner(signer, plan.keyUsed)))
		}
	}
	if password != "" && mode != AuthKey {
		plan.methods = append(plan.methods, ssh.Password(password), keyboardInteractive(password))
	}
	if len(plan.methods) == 0 {
		if mode == AuthKey {
			return nil, errors.New(L("该主机使用密钥登录，但没有可用的私钥：请选择私钥，或在默认凭据中设置"))
		}
		if mode == AuthPassword {
			return nil, errors.New(L("该主机使用密码登录，但没有可用的密码：请填写密码，或在默认凭据中设置"))
		}
		return nil, errors.New(L("没有可用的凭据：请为主机设置密码或私钥，或在默认凭据中设置"))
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

func loadSigner(path, passphrase, certificatePath string) (ssh.Signer, error) {
	path = expandHome(path)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf(L("读取私钥 %s 失败：%w"), path, err)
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
		return nil, fmt.Errorf(L("解密私钥 %s 失败：口令不正确？"), path)
	}
	signer, parseErr = ssh.ParsePrivateKey(data)
	if parseErr == nil {
		return withCertificate(signer, path, certificatePath)
	}
	var missing *ssh.PassphraseMissingError
	if errors.As(parseErr, &missing) {
		return nil, fmt.Errorf(L("私钥 %s 已加密，需要口令：请在主机或默认凭据中填写密钥口令"), path)
	}
	return nil, fmt.Errorf(L("无法解析私钥 %s：%w"), path, parseErr)
}

// withCertificate wraps a private key as an OpenSSH certificate signer when a
// certificate is configured or a sibling "<key>-cert.pub" exists. This is
// what makes a CA-signed SSH certificate work exactly like ssh(1).
func withCertificate(signer ssh.Signer, keyPath, certificatePath string) (ssh.Signer, error) {
	certificatePath = expandHome(strings.TrimSpace(certificatePath))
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
		return nil, fmt.Errorf(L("读取 SSH 证书 %s 失败：%w"), certificatePath, err)
	}
	pub, _, _, _, err := ssh.ParseAuthorizedKey(data)
	if err != nil {
		return nil, fmt.Errorf(L("解析 SSH 证书 %s 失败：%w"), certificatePath, err)
	}
	cert, ok := pub.(*ssh.Certificate)
	if !ok {
		return nil, fmt.Errorf(L("%s 不是 OpenSSH 证书"), certificatePath)
	}
	if !bytes.Equal(cert.Key.Marshal(), signer.PublicKey().Marshal()) {
		return nil, fmt.Errorf(L("证书 %s 与私钥 %s 不匹配"), certificatePath, keyPath)
	}
	certSigner, err := ssh.NewCertSigner(cert, signer)
	if err != nil {
		return nil, fmt.Errorf(L("加载 SSH 证书失败：%w"), err)
	}
	return certSigner, nil
}
