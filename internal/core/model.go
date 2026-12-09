package core

import "github.com/wuhen8/fletra/internal/model"

// Compatibility aliases while the root package is being split. New code should
// import internal/model directly; these aliases will shrink as call sites move.
const (
	ProtocolSSH    = model.ProtocolSSH
	ProtocolTelnet = model.ProtocolTelnet
	ProtocolSerial = model.ProtocolSerial
	ProtocolFTP    = model.ProtocolFTP
	ProtocolAgent  = model.ProtocolAgent

	SerialParityNone = model.SerialParityNone
	SerialParityOdd  = model.SerialParityOdd
	SerialParityEven = model.SerialParityEven

	SerialFlowNone     = model.SerialFlowNone
	SerialFlowHardware = model.SerialFlowHardware
	SerialFlowSoftware = model.SerialFlowSoftware

	AuthAuto     = model.AuthAuto
	AuthPassword = model.AuthPassword
	AuthKey      = model.AuthKey

	FlowShell  = model.FlowShell
	FlowPython = model.FlowPython
)

type (
	Config              = model.Config
	CredentialConfig    = model.CredentialConfig
	CredentialView      = model.CredentialView
	CredentialInput     = model.CredentialInput
	Settings            = model.Settings
	CommandBlock        = model.CommandBlock
	SecretVariable      = model.SecretVariable
	OrchestrationConfig = model.OrchestrationConfig
	TaskConfig          = model.TaskConfig
	HostConfig          = model.HostConfig
	HostSummary         = model.HostSummary
	HostInput           = model.HostInput
	ConnectResult       = model.ConnectResult
	ConnectionStatus    = model.ConnectionStatus
	HostStatusEvent     = model.HostStatusEvent
	ShellInfo           = model.ShellInfo
	ShellChunk          = model.ShellChunk
	ShellClosed         = model.ShellClosed
	ExecEvent           = model.ExecEvent
	UploadEvent         = model.UploadEvent
	FileEntry           = model.FileEntry
	Directory           = model.Directory
	FileDocument        = model.FileDocument
	UploadReport        = model.UploadReport
	CommandResult       = model.CommandResult
)
