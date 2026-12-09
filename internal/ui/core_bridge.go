package ui

import (
	"context"
	"os"

	"github.com/pkg/sftp"

	svc "github.com/wuhen8/fletra/internal/service"

	"github.com/wuhen8/fletra/internal/core"
)

// Type aliases keep the UI and orchestration package on the core domain types
// while the implementation lives in internal/core.
type (
	App                  = core.App
	AgentCommandShell    = core.AgentCommandShell
	AgentHub             = core.AgentHub
	AgentShell           = core.AgentShell
	Connection           = core.Connection
	ExecLogEntry         = core.ExecLogEntry
	ExecTarget           = core.ExecTarget
	HostKeyDecision      = core.HostKeyDecision
	HostKeyMismatchError = core.HostKeyMismatchError
	HostKeyPrompter      = core.HostKeyPrompter
	Hub                  = core.Hub
	SerialShell          = core.SerialShell
	Shell                = core.Shell
	Store                = core.Store
	TelnetShell          = core.TelnetShell
	TerminalSession      = core.TerminalSession
	execTarget           = core.ExecTarget
	uploadItem           = UploadItem
	Vault                = core.Vault

	UploadItem        = svc.UploadItem
	TransferState     = svc.TransferState
	TransferCallbacks = svc.TransferCallbacks
	transferCallbacks = svc.TransferCallbacks

	Hosts       = svc.Hosts
	Files       = svc.Files
	Batch       = svc.Batch
	Credentials = svc.Credentials
	Sessions    = svc.Sessions

	Config              = core.Config
	CredentialConfig    = core.CredentialConfig
	CredentialView      = core.CredentialView
	CredentialInput     = core.CredentialInput
	Settings            = core.Settings
	CommandBlock        = core.CommandBlock
	SecretVariable      = core.SecretVariable
	OrchestrationConfig = core.OrchestrationConfig
	TaskConfig          = core.TaskConfig
	HostConfig          = core.HostConfig
	HostSummary         = core.HostSummary
	HostInput           = core.HostInput
	ConnectResult       = core.ConnectResult
	ConnectionStatus    = core.ConnectionStatus
	HostStatusEvent     = core.HostStatusEvent
	ShellInfo           = core.ShellInfo
	ShellChunk          = core.ShellChunk
	ShellClosed         = core.ShellClosed
	ExecEvent           = core.ExecEvent
	UploadEvent         = core.UploadEvent
	FileEntry           = core.FileEntry
	Directory           = core.Directory
	FileDocument        = core.FileDocument
	UploadReport        = core.UploadReport
	CommandResult       = core.CommandResult
)

const (
	ProtocolSSH    = core.ProtocolSSH
	ProtocolTelnet = core.ProtocolTelnet
	ProtocolSerial = core.ProtocolSerial
	ProtocolFTP    = core.ProtocolFTP
	ProtocolAgent  = core.ProtocolAgent

	SerialParityNone = core.SerialParityNone
	SerialParityOdd  = core.SerialParityOdd
	SerialParityEven = core.SerialParityEven

	SerialFlowNone     = core.SerialFlowNone
	SerialFlowHardware = core.SerialFlowHardware
	SerialFlowSoftware = core.SerialFlowSoftware

	AuthAuto     = core.AuthAuto
	AuthPassword = core.AuthPassword
	AuthKey      = core.AuthKey

	FlowShell  = core.FlowShell
	FlowPython = core.FlowPython

	HostKeyDecisionCancel = core.HostKeyDecisionCancel
	HostKeyDecisionOnce   = core.HostKeyDecisionOnce
	HostKeyDecisionSave   = core.HostKeyDecisionSave

	ExecAsUser      = core.ExecAsUser
	LanguageChinese = core.LanguageChinese
	LanguageEnglish = core.LanguageEnglish

	ExecAsRoot = core.ExecAsRoot

	agentCommandPrompt = core.AgentCommandPrompt

	telnetIAC      = core.TelnetIAC
	telnetDONT     = core.TelnetDONT
	telnetDO       = core.TelnetDO
	telnetWONT     = core.TelnetWONT
	telnetWILL     = core.TelnetWILL
	telnetSB       = core.TelnetSB
	telnetSE       = core.TelnetSE
	telnetOptBIN   = core.TelnetOptBIN
	telnetOptECHO  = core.TelnetOptECHO
	telnetOptSGA   = core.TelnetOptSGA
	telnetOptTTYPE = core.TelnetOptTTYPE
	telnetOptNAWS  = core.TelnetOptNAWS
	telnetOptLM    = core.TelnetOptLM
)

var (
	HostStatus         = core.HostStatus
	supportedLanguages = core.SupportedLanguages
	defaultSerialBreak = core.DefaultSerialBreak
	ShellData          = core.ShellData
)

func NewApp(dir string) (*App, error) { return core.NewApp(dir) }

func NewHub(store *Store) *Hub { return core.NewHub(store) }

func NewAgentHub(store *Store) *AgentHub { return core.NewAgentHub(store) }

func OpenStore(dir string) (*Store, error) { return core.OpenStore(dir) }

func L(format string, args ...any) string { return core.L(format, args...) }

func SetLanguage(lang string) { core.SetLanguage(lang) }

func NearestInt(v int, options []int) int { return core.NearestInt(v, options) }

func SafeLogFileName(name string) string { return core.SafeLogFileName(name) }

func safeLogFileName(name string) string { return core.SafeLogFileName(name) }

func CloneOrchestration(o OrchestrationConfig) OrchestrationConfig { return core.CloneOrchestration(o) }

func cloneOrchestration(o OrchestrationConfig) OrchestrationConfig { return core.CloneOrchestration(o) }

func UniqueStrings(in []string) []string { return core.UniqueStrings(in) }

func uniqueStrings(in []string) []string { return core.UniqueStrings(in) }

func NewOrchestrationID() string { return core.NewOrchestrationID() }

func newOrchestrationID() string { return core.NewOrchestrationID() }

var secretNamePattern = core.SecretNamePattern

var secretRefPattern = core.SecretRefPattern

func normalizeSecretName(name string) string { return core.NormalizeSecretName(name) }

func flowSecretFileContent(env map[string]string) string { return core.FlowSecretFileContent(env) }

func shellQuote(s string) string { return core.ShellQuote(s) }

func nextExecLogID() string { return core.NextExecLogID() }

func execLogUsername(h HostSummary, as string) string { return core.ExecLogUsername(h, as) }

func groupDisplayName(name string) string { return core.GroupDisplayName(name) }

func cloneTask(t TaskConfig) TaskConfig { return core.CloneTask(t) }

func newTaskID() string { return core.NewTaskID() }

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	return core.WriteFileAtomic(path, data, mode)
}

func mqttPasswordKey() string { return core.MQTTPasswordKey() }

func hostPasswordKey(id string) string { return core.HostPasswordKey(id) }

func hostPassphraseKey(id string) string { return core.HostPassphraseKey(id) }

func hostRootPasswordKey(id string) string { return core.HostRootPasswordKey(id) }

func credentialPasswordKey(id string) string { return core.CredentialPasswordKey(id) }

func credentialPassphraseKey(id string) string { return core.CredentialPassphraseKey(id) }

func newCredentialID() string { return core.NewCredentialID() }

func expandHome(p string) string { return core.ExpandHome(p) }

func ShellQuote(s string) string { return core.ShellQuote(s) }

func CloseSFTPOnCancel(ctx context.Context, client *sftp.Client) func() bool {
	return core.CloseSFTPOnCancel(ctx, client)
}

func normalizeGroupName(name string) string { return core.NormalizeGroupName(name) }

func newHostID() string { return core.NewHostID() }

func defaultSettings() Settings { return core.DefaultSettings() }

func touch(h *HostConfig) { core.TouchHost(h) }

func labelIs(label, source string) bool { return core.LabelIs(label, source) }

func newCommandBlockID() string { return core.NewCommandBlockID() }

func secretEnvName(name string) string { return core.SecretEnvName(name) }

func normalizeLanguage(code string) string { return core.NormalizeLanguage(code) }

func normalizeBrokerURL(raw string) string { return core.NormalizeBrokerURL(raw) }

func languageLabel(code string) string { return core.LanguageLabel(code) }

func languageCode(label string) string { return core.LanguageCode(label) }

func currentLocale() string { return core.CurrentLocale() }

func newTransferState() *TransferState { return NewTransferState() }

func hasHan(s string) bool { return core.HasHan(s) }

func englishTranslation(source string) (string, bool) { return core.EnglishTranslation(source) }

func reserveSerialPort(device string) (func(), error) { return core.ReserveSerialPort(device) }

func hostAddress(hc HostConfig) string { return core.HostAddress(hc) }

func NewHosts(app *App) *Hosts { return svc.NewHosts(app) }

func NewFiles(app *App) *Files { return svc.NewFiles(app) }

func NewFilesAt(app *App, key string) *Files { return svc.NewFilesAt(app, key) }

func NewBatch(app *App) *Batch { return svc.NewBatch(app) }

func NewCredentials(app *App) *Credentials { return svc.NewCredentials(app) }

func NewSessions(app *App) *Sessions { return svc.NewSessions(app) }

func NewTransferState() *TransferState { return svc.NewTransferState() }

func removeAll(client *sftp.Client, remotePath string) error {
	return svc.RemoveAll(client, remotePath)
}

func mkdirAll(client *sftp.Client, dir string) error { return svc.MkdirAll(client, dir) }

func copyLocalToRemote(ctx context.Context, client *sftp.Client, local, remote string, progress func(sent, size int64)) error {
	return svc.CopyLocalToRemote(ctx, client, local, remote, progress)
}

func buildUploadPlan(localPaths []string, remoteDir string) ([]uploadItem, error) {
	return svc.BuildUploadPlan(localPaths, remoteDir)
}

func downloadTo(ctx context.Context, client *sftp.Client, remote, local string) error {
	return svc.DownloadTo(ctx, client, remote, local)
}

func defaultSSHConfigPath() string { return svc.DefaultSSHConfigPath() }

func localSSHUser() string { return svc.LocalSSHUser() }

var (
	errRemoteChanged     = svc.ErrRemoteChanged
	errTransferPaused    = svc.ErrTransferPaused
	errTransferCancelled = svc.ErrTransferCancelled
)

func remoteTransferPart(remote string, taskID, generation int) string {
	return svc.RemoteTransferPart(remote, taskID, generation)
}

func localTransferPart(local string, taskID, generation int) string {
	return svc.LocalTransferPart(local, taskID, generation)
}
