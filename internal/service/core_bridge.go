package service

import (
	"context"

	"github.com/pkg/sftp"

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
	Vault                = core.Vault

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
)

var (
	HostStatus = core.HostStatus
	ShellData  = core.ShellData
)

func NewApp(dir string) (*App, error) { return core.NewApp(dir) }

func NewHub(store *Store) *Hub { return core.NewHub(store) }

func NewAgentHub(store *Store) *AgentHub { return core.NewAgentHub(store) }

func OpenStore(dir string) (*Store, error) { return core.OpenStore(dir) }

func L(format string, args ...any) string { return core.L(format, args...) }

func SetLanguage(lang string) { core.SetLanguage(lang) }

func NearestInt(v int, options []int) int { return core.NearestInt(v, options) }

func SafeLogFileName(name string) string { return core.SafeLogFileName(name) }

func CloneOrchestration(o OrchestrationConfig) OrchestrationConfig { return core.CloneOrchestration(o) }

func UniqueStrings(in []string) []string { return core.UniqueStrings(in) }

func NewOrchestrationID() string { return core.NewOrchestrationID() }

func hostPasswordKey(id string) string { return core.HostPasswordKey(id) }

func hostPassphraseKey(id string) string { return core.HostPassphraseKey(id) }

func hostRootPasswordKey(id string) string { return core.HostRootPasswordKey(id) }

func hostProxyPasswordKey(id string) string { return core.HostProxyPasswordKey(id) }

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

func touch(h *HostConfig) { core.TouchHost(h) }
