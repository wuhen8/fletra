package core

import (
	"context"
	"os"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"github.com/wuhen8/fletra/internal/auth"
)

// Compatibility exports used while the UI layer still lives in internal/service.

func SafeLogFileName(name string) string { return safeLogFileName(name) }

func CloneOrchestration(o OrchestrationConfig) OrchestrationConfig { return cloneOrchestration(o) }

func UniqueStrings(in []string) []string { return uniqueStrings(in) }

func NewOrchestrationID() string { return newOrchestrationID() }

// SecretNamePattern is the accepted shape for secret variable names.
var SecretNamePattern = secretNamePattern

func NormalizeSecretName(name string) string { return normalizeSecretName(name) }

var SecretRefPattern = secretRefPattern

func FlowSecretFileContent(env map[string]string) string { return flowSecretFileContent(env) }

func NextExecLogID() string { return nextExecLogID() }

func ExecLogUsername(h HostSummary, as string) string { return execLogUsername(h, as) }

func GroupDisplayName(name string) string { return groupDisplayName(name) }

func CloneTask(t TaskConfig) TaskConfig { return cloneTask(t) }

func NewTaskID() string { return newTaskID() }

func WriteFileAtomic(path string, data []byte, mode os.FileMode) error {
	return writeFileAtomic(path, data, mode)
}

func MQTTPasswordKey() string { return mqttPasswordKey() }

func HostPasswordKey(id string) string { return hostPasswordKey(id) }

func HostPassphraseKey(id string) string { return hostPassphraseKey(id) }

func HostRootPasswordKey(id string) string { return hostRootPasswordKey(id) }

func HostProxyPasswordKey(id string) string { return hostProxyPasswordKey(id) }

func CredentialPasswordKey(id string) string { return credentialPasswordKey(id) }

func CredentialPassphraseKey(id string) string { return credentialPassphraseKey(id) }

func NewCredentialID() string { return newCredentialID() }

func ExpandHome(p string) string { return expandHome(p) }

// EnsureKey exposes the keyed connection path used by the file service.
func (h *Hub) EnsureKey(ctx context.Context, hostID, key string, override *auth.Override) (*Connection, error) {
	return h.ensureKey(ctx, hostID, key, override)
}

func CloseSFTPOnCancel(ctx context.Context, client *sftp.Client) func() bool {
	return closeSFTPOnCancel(ctx, client)
}

// ClientSnapshot returns the connection's SSH client under its lock.
func (c *Connection) ClientSnapshot() *ssh.Client {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.client
}

func NormalizeGroupName(name string) string { return normalizeGroupName(name) }

func NewHostID() string { return newHostID() }

func DefaultSettings() Settings { return defaultSettings() }

func TouchHost(h *HostConfig) { touch(h) }

func LabelIs(label, source string) bool { return labelIs(label, source) }

func NewCommandBlockID() string { return newCommandBlockID() }

func SecretEnvName(name string) string { return secretEnvName(name) }

func NormalizeLanguage(code string) string { return normalizeLanguage(code) }

func NormalizeBrokerURL(raw string) string { return normalizeBrokerURL(raw) }

var SupportedLanguages = supportedLanguages

var DefaultSerialBreak = defaultSerialBreak

func LanguageLabel(code string) string { return languageLabel(code) }

func LanguageCode(label string) string { return languageCode(label) }

func CurrentLocale() string { return currentLocale() }

// Close closes the connection; it is the exported testable form of close.
func (c *Connection) Close() { c.close() }

// KeepAliveChannel reports the current keepalive stop channel.
func (c *Connection) KeepAliveChannel() chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.kaStop
}

const (
	TelnetIAC      = telnetIAC
	TelnetDONT     = telnetDONT
	TelnetDO       = telnetDO
	TelnetWONT     = telnetWONT
	TelnetWILL     = telnetWILL
	TelnetSB       = telnetSB
	TelnetSE       = telnetSE
	TelnetOptBIN   = telnetOptBIN
	TelnetOptECHO  = telnetOptECHO
	TelnetOptSGA   = telnetOptSGA
	TelnetOptTTYPE = telnetOptTTYPE
	TelnetOptNAWS  = telnetOptNAWS
	TelnetOptLM    = telnetOptLM
)

func HasHan(s string) bool { return hasHan(s) }

func EnglishTranslation(source string) (string, bool) { return englishTranslation(source) }

func ReserveSerialPort(device string) (func(), error) { return reserveSerialPort(device) }

func HostAddress(hc HostConfig) string { return hostAddress(hc) }

const AgentCommandPrompt = agentCommandPrompt
