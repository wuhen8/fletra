package model

import "time"

// Connection protocols a host may use.
const (
	ProtocolSSH    = "ssh"
	ProtocolTelnet = "telnet"
	ProtocolSerial = "serial"
	ProtocolFTP    = "ftp"
	// ProtocolAgent is an MQTT-discovered device. It has no TCP address and
	// no interactive shell; Fletra talks to it through the MQTT broker.
	ProtocolAgent = "agent"
)

// Serial line settings. Values are stored as plain strings so config files
// stay readable and old records without them can fall back to 8N1.
const (
	SerialParityNone = "none"
	SerialParityOdd  = "odd"
	SerialParityEven = "even"

	SerialFlowNone     = "none"
	SerialFlowHardware = "hardware"
	SerialFlowSoftware = "software"
)

// Authentication modes a host may use.
const (
	// AuthAuto uses the host's explicitly configured key first, then its
	// explicitly configured password, then the default credential. It never
	// discovers keys or agents from the local system.
	AuthAuto = "auto"
	// AuthPassword uses only a password.
	AuthPassword = "password"
	// AuthKey uses only a private key.
	AuthKey = "key"
)

// Config is what the app keeps in config.json.
type Config struct {
	Hosts       []HostConfig          `json:"hosts"`
	Credentials []CredentialConfig    `json:"credentials,omitempty"`
	Groups      []string              `json:"groups,omitempty"`
	Flows       []OrchestrationConfig `json:"orchestrations,omitempty"`
	Tasks       []TaskConfig          `json:"tasks,omitempty"`
	KnownHosts  map[string]string     `json:"knownHosts"`
	Settings    Settings              `json:"settings"`
}

// CredentialConfig is one reusable login identity. Secrets stay in the
// vault; this record only names the public parts.
type CredentialConfig struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Username        string    `json:"username"`
	AuthMode        string    `json:"authMode"`
	KeyPath         string    `json:"keyPath,omitempty"`
	CertificatePath string    `json:"certificatePath,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// CredentialView is the safe view of a credential shown in the UI.
type CredentialView struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Username        string `json:"username"`
	AuthMode        string `json:"authMode"`
	KeyPath         string `json:"keyPath"`
	CertificatePath string `json:"certificatePath"`
	HasPassword     bool   `json:"hasPassword"`
	HasKey          bool   `json:"hasKey"`
	HasPassphrase   bool   `json:"hasPassphrase"`
	AuthLabel       string `json:"authLabel"`
	IsDefault       bool   `json:"isDefault"`
}

// CredentialInput creates or updates a credential.
type CredentialInput struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Username          string `json:"username"`
	AuthMode          string `json:"authMode"`
	KeyPath           string `json:"keyPath"`
	CertificatePath   string `json:"certificatePath"`
	Password          string `json:"password"`
	PasswordChanged   bool   `json:"passwordChanged"`
	Passphrase        string `json:"passphrase"`
	PassphraseChanged bool   `json:"passphraseChanged"`
	ClearPassword     bool   `json:"clearPassword"`
	ClearPassphrase   bool   `json:"clearPassphrase"`
}

// Settings are the app's preferences.
type Settings struct {
	Language string `json:"language,omitempty"`
	// Theme is the app's UI appearance: system, light or dark. It is kept
	// separate from TerminalTheme, which selects the terminal ANSI palette.
	Theme               string `json:"theme,omitempty"`
	Concurrency         int    `json:"concurrency"`
	ConnectTimeoutSec   int    `json:"connectTimeoutSec"`
	DefaultCredentialID string `json:"defaultCredentialId,omitempty"`
	SSHConfigPath       string `json:"sshConfigPath,omitempty"`
	SSHConfigGroup      string `json:"sshConfigGroup,omitempty"`
	LogEnabled          bool   `json:"logEnabled"`
	LogDir              string `json:"logDir,omitempty"`
	LogFileName         string `json:"logFileName,omitempty"`
	TaskLogEnabled      bool   `json:"taskLogEnabled,omitempty"`
	TaskLogSuccessDir   string `json:"taskLogSuccessDir,omitempty"`
	TaskLogSuccessName  string `json:"taskLogSuccessName,omitempty"`
	TaskLogFailureDir   string `json:"taskLogFailureDir,omitempty"`
	TaskLogFailureName  string `json:"taskLogFailureName,omitempty"`
	TerminalView        string `json:"terminalView,omitempty"`
	LocalShell          string `json:"localShell,omitempty"`
	SyncTerminalInput   bool   `json:"syncTerminalInput,omitempty"`
	AutoCopySelection   bool   `json:"autoCopySelection,omitempty"`
	RightClickPaste     bool   `json:"rightClickPaste,omitempty"`
	// SkipMultilinePasteConfirm defaults to false, so a config written before
	// the dialog existed still gets the safer behavior without a migration.
	SkipMultilinePasteConfirm bool             `json:"skipMultilinePasteConfirm,omitempty"`
	TerminalFontFamily        string           `json:"terminalFontFamily,omitempty"`
	TerminalFontSize          int              `json:"terminalFontSize,omitempty"`
	TerminalLineHeight        float64          `json:"terminalLineHeight,omitempty"`
	TerminalPadding           int              `json:"terminalPadding,omitempty"`
	TerminalTheme             string           `json:"terminalTheme,omitempty"`
	TerminalCursorStyle       string           `json:"terminalCursorStyle,omitempty"`
	TerminalScrollback        int              `json:"terminalScrollback,omitempty"`
	TerminalDisableIME        bool             `json:"terminalDisableIme,omitempty"`
	SkipCloseConfirm          bool             `json:"skipCloseConfirm,omitempty"`
	CommandBlocks             []CommandBlock   `json:"commandBlocks,omitempty"`
	SecretVariables           []SecretVariable `json:"secretVariables,omitempty"`
	SecretProtectSalt         string           `json:"secretProtectSalt,omitempty"`
	SecretProtectHash         string           `json:"secretProtectHash,omitempty"`

	// MQTT Agent discovery. The broker password and Ed25519 private key are
	// kept in the vault, never in config.json.
	MQTTEnabled            bool     `json:"mqttEnabled,omitempty"`
	MQTTBrokerURL          string   `json:"mqttBrokerUrl,omitempty"`
	MQTTClientID           string   `json:"mqttClientId,omitempty"`
	MQTTUsername           string   `json:"mqttUsername,omitempty"`
	MQTTCACert             string   `json:"mqttCaCert,omitempty"`
	MQTTInsecureSkipVerify bool     `json:"mqttInsecureSkipVerify,omitempty"`
	MQTTCommandTimeoutSec  int      `json:"mqttCommandTimeoutSec,omitempty"`
	MQTTDefaultGroup       string   `json:"mqttDefaultGroup,omitempty"`
	MQTTIgnoredAgents      []string `json:"mqttIgnoredAgents,omitempty"`
}

// CommandBlock is a named command kept for one-click sending from a terminal.
type CommandBlock struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Command string `json:"command"`
}

// SecretVariable is one named encrypted value. The value itself lives in the
// vault; settings only keep the name so the list can be shown masked.
type SecretVariable struct {
	Name      string    `json:"name"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Orchestration script types.
const (
	FlowShell  = "shell"
	FlowPython = "python"
)

// OrchestrationConfig is a portable script package: execution content only.
// Target host selection, concurrency and run history live in TaskConfig, so a
// package can be exported and shared without leaking or hard-coding hosts.
type OrchestrationConfig struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Description   string    `json:"description,omitempty"`
	ScriptType    string    `json:"scriptType"`
	Script        string    `json:"script"`
	InputFiles    []string  `json:"inputFiles,omitempty"`
	RemoteDir     string    `json:"remoteDir,omitempty"`
	ArtifactPaths []string  `json:"artifactPaths,omitempty"`
	RunAs         string    `json:"runAs,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// TaskConfig binds one orchestration package to a reusable host selection.
// The task can be saved and run repeatedly; its own run history and log
// identity stay separate from the package itself.
type TaskConfig struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Description      string   `json:"description,omitempty"`
	FlowID           string   `json:"flowId"`
	Groups           []string `json:"groups,omitempty"`
	IncludeUngrouped bool     `json:"includeUngrouped,omitempty"`
	HostIDs          []string `json:"hostIds,omitempty"`
	ExcludeHostIDs   []string `json:"excludeHostIds,omitempty"`
	Concurrency      int      `json:"concurrency,omitempty"`
	// TimeoutMinutes caps the whole run; 0 means no limit (stop manually).
	TimeoutMinutes int       `json:"timeoutMinutes,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
	LastRunAt      time.Time `json:"lastRunAt,omitempty"`
	LastStatus     string    `json:"lastStatus,omitempty"`
	LastResult     string    `json:"lastResult,omitempty"`
}

// HostConfig is a host as it is stored; secrets are kept apart, in the vault.
type HostConfig struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Protocol        string `json:"protocol,omitempty"`
	Address         string `json:"address"`
	Port            int    `json:"port"`
	SerialPort      string `json:"serialPort,omitempty"`
	SerialBaud      int    `json:"serialBaud,omitempty"`
	SerialDataBits  int    `json:"serialDataBits,omitempty"`
	SerialStopBits  int    `json:"serialStopBits,omitempty"`
	SerialParity    string `json:"serialParity,omitempty"`
	SerialFlow      string `json:"serialFlow,omitempty"`
	Username        string `json:"username"`
	CredentialID    string `json:"credentialId,omitempty"`
	Group           string `json:"group"`
	AuthMode        string `json:"authMode"`
	KeyPath         string `json:"keyPath"`
	CertificatePath string `json:"certificatePath,omitempty"`
	ProxyJump       string `json:"proxyJump,omitempty"`
	// ProxyCommand is OpenSSH's ProxyCommand equivalent: a local command whose
	// stdin/stdout carry the SSH stream. ProxyCommandEnabled must be true
	// before it runs; commands imported from ssh_config stay disabled until
	// the user confirms them in the host editor.
	ProxyCommand        string `json:"proxyCommand,omitempty"`
	ProxyCommandEnabled bool   `json:"proxyCommandEnabled,omitempty"`
	// ProxyCommandImported marks that an SSH config sync has already consumed
	// this field. Later syncs must not overwrite a command the user confirmed
	// or edited, matching Motty's first-import behavior.
	ProxyCommandImported bool `json:"proxyCommandImported,omitempty"`
	// ProxyType routes SSH through a SOCKS5 or HTTP CONNECT proxy: "socks5"
	// or "http". Empty connects directly. ProxyJump and a proxy combine:
	// the first jump is dialed through the proxy.
	ProxyType     string `json:"proxyType,omitempty"`
	ProxyAddress  string `json:"proxyAddress,omitempty"`
	ProxyPort     int    `json:"proxyPort,omitempty"`
	ProxyUsername string `json:"proxyUsername,omitempty"`
	// ProxyPassword is only held in memory while connecting; the vault is the
	// source of truth.
	ProxyPassword string `json:"-"`
	FTPS          bool   `json:"ftps,omitempty"`
	// KeepAliveInterval and KeepAliveCountMax follow OpenSSH's
	// ServerAliveInterval/ServerAliveCountMax. Zero values mean the app
	// defaults (30 seconds and 3 failed probes); KeepAliveDisabled turns
	// the probes off for this host.
	KeepAliveInterval int  `json:"keepAliveInterval,omitempty"`
	KeepAliveCountMax int  `json:"keepAliveCountMax,omitempty"`
	KeepAliveDisabled bool `json:"keepAliveDisabled,omitempty"`
	// LoginBlockID names a saved command block to run after this SSH host's
	// shell is ready. It is empty when nothing runs automatically.
	LoginBlockID string `json:"loginBlockId,omitempty"`
	// AutoTrustHostKey accepts and saves the first host key seen for this
	// host. It is set by CSV imports; manually added hosts always confirm.
	AutoTrustHostKey bool `json:"autoTrustHostKey,omitempty"`
	// AgentID is the MAC-derived ID the MQTT agent reports in sys/<id>/status.
	// It is only set for auto-discovered ProtocolAgent hosts.
	AgentID   string    `json:"agentId,omitempty"`
	Source    string    `json:"source,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// HostSummary is a host as the app shows it. It never carries secrets.
type HostSummary struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	Protocol            string `json:"protocol"`
	Address             string `json:"address"`
	Port                int    `json:"port"`
	SerialPort          string `json:"serialPort"`
	SerialBaud          int    `json:"serialBaud"`
	SerialDataBits      int    `json:"serialDataBits"`
	SerialStopBits      int    `json:"serialStopBits"`
	SerialParity        string `json:"serialParity"`
	SerialFlow          string `json:"serialFlow"`
	Username            string `json:"username"`
	StoredUsername      string `json:"storedUsername,omitempty"`
	CredentialID        string `json:"credentialId"`
	CredentialName      string `json:"credentialName"`
	Group               string `json:"group"`
	AuthMode            string `json:"authMode"`
	KeyPath             string `json:"keyPath"`
	CertificatePath     string `json:"certificatePath"`
	ProxyJump           string `json:"proxyJump"`
	ProxyCommand        string `json:"proxyCommand,omitempty"`
	ProxyCommandEnabled bool   `json:"proxyCommandEnabled,omitempty"`
	ProxyType           string `json:"proxyType,omitempty"`
	ProxyAddress        string `json:"proxyAddress,omitempty"`
	ProxyPort           int    `json:"proxyPort,omitempty"`
	ProxyUsername       string `json:"proxyUsername,omitempty"`
	HasProxyPassword    bool   `json:"hasProxyPassword,omitempty"`
	FTPS                bool   `json:"ftps"`
	KeepAliveInterval   int    `json:"keepAliveInterval"`
	KeepAliveCountMax   int    `json:"keepAliveCountMax"`
	KeepAliveDisabled   bool   `json:"keepAliveDisabled"`
	LoginBlockID        string `json:"loginBlockId"`
	AgentID             string `json:"agentId,omitempty"`
	HasPassword         bool   `json:"hasPassword"`
	HasKeyPassphrase    bool   `json:"hasKeyPassphrase"`
	HasKey              bool   `json:"hasKey"`
	HasRootPassword     bool   `json:"hasRootPassword"`
	AuthLabel           string `json:"authLabel"`
	KeySource           string `json:"keySource"`
	PasswordSource      string `json:"passwordSource"`
	UsesDefault         bool   `json:"usesDefault"`
	Fingerprint         string `json:"fingerprint"`
	AutoTrustHostKey    bool   `json:"autoTrustHostKey"`
}

// HostInput is what the editor sends to save a host. Password is only
// written when PasswordChanged is true, so the page never needs to know the
// stored one.
type HostInput struct {
	ID                   string `json:"id"`
	Name                 string `json:"name"`
	Protocol             string `json:"protocol"`
	Address              string `json:"address"`
	Port                 int    `json:"port"`
	SerialPort           string `json:"serialPort"`
	SerialBaud           int    `json:"serialBaud"`
	SerialDataBits       int    `json:"serialDataBits"`
	SerialStopBits       int    `json:"serialStopBits"`
	SerialParity         string `json:"serialParity"`
	SerialFlow           string `json:"serialFlow"`
	Username             string `json:"username"`
	CredentialID         string `json:"credentialId"`
	Group                string `json:"group"`
	AuthMode             string `json:"authMode"`
	KeyPath              string `json:"keyPath"`
	CertificatePath      string `json:"certificatePath"`
	ProxyJump            string `json:"proxyJump"`
	ProxyCommand         string `json:"proxyCommand,omitempty"`
	ProxyCommandEnabled  bool   `json:"proxyCommandEnabled,omitempty"`
	ProxyCommandImported bool   `json:"proxyCommandImported,omitempty"`
	ProxyType            string `json:"proxyType,omitempty"`
	ProxyAddress         string `json:"proxyAddress,omitempty"`
	ProxyPort            int    `json:"proxyPort,omitempty"`
	ProxyUsername        string `json:"proxyUsername,omitempty"`
	ProxyPassword        string `json:"proxyPassword,omitempty"`
	ProxyPasswordChanged bool   `json:"proxyPasswordChanged,omitempty"`
	FTPS                 bool   `json:"ftps"`
	KeepAliveInterval    int    `json:"keepAliveInterval"`
	KeepAliveCountMax    int    `json:"keepAliveCountMax"`
	KeepAliveDisabled    bool   `json:"keepAliveDisabled"`
	LoginBlockID         string `json:"loginBlockId"`
	Password             string `json:"password"`
	PasswordChanged      bool   `json:"passwordChanged"`
	RootPassword         string `json:"rootPassword"`
	RootPasswordChanged  bool   `json:"rootPasswordChanged"`
	Source               string `json:"source,omitempty"`
	KeyPassphrase        string `json:"keyPassphrase"`
	KeyPassphraseChanged bool   `json:"keyPassphraseChanged"`
	// AutoTrustHostKey is only changed when AutoTrustHostKeyChanged is true,
	// so editing a host does not silently remove an import-time policy.
	AutoTrustHostKey        bool `json:"autoTrustHostKey"`
	AutoTrustHostKeyChanged bool `json:"autoTrustHostKeyChanged"`
}

// ConnectResult is the outcome of one host's login, for a single host or a
// batch.
type ConnectResult struct {
	HostID         string `json:"hostId"`
	Ok             bool   `json:"ok"`
	Auth           string `json:"auth"`
	AuthSource     string `json:"authSource"`
	LatencyMs      int64  `json:"latencyMs"`
	ServerVersion  string `json:"serverVersion"`
	Error          string `json:"error"`
	HostKeyChanged bool   `json:"hostKeyChanged"`
	HostKey        string `json:"hostKey"`
	Warning        string `json:"warning"`
}

// ConnectionStatus is what the app knows about a host's connection.
type ConnectionStatus struct {
	HostID        string    `json:"hostId"`
	Connected     bool      `json:"connected"`
	Auth          string    `json:"auth"`
	AuthSource    string    `json:"authSource"`
	LatencyMs     int64     `json:"latencyMs"`
	ServerVersion string    `json:"serverVersion"`
	Since         time.Time `json:"since"`
}

// HostStatusEvent is sent when a connection starts, succeeds or ends.
type HostStatusEvent struct {
	HostID        string `json:"hostId"`
	Status        string `json:"status"` // connecting | connected | disconnected | error
	Auth          string `json:"auth"`
	AuthSource    string `json:"authSource"`
	LatencyMs     int64  `json:"latencyMs"`
	ServerVersion string `json:"serverVersion"`
	Error         string `json:"error"`
}

// ShellInfo describes a terminal session.
type ShellInfo struct {
	ShellID string `json:"shellId"`
	HostID  string `json:"hostId"`
}

// ShellChunk carries terminal output, base64 encoded so that bytes survive
// JSON.
type ShellChunk struct {
	ShellID string `json:"shellId"`
	Data    string `json:"data"`
}

// ShellClosed tells the page a terminal ended.
type ShellClosed struct {
	ShellID string `json:"shellId"`
	Reason  string `json:"reason"`
}

// ExecEvent is one step of a command run on a host.
type ExecEvent struct {
	HostID     string `json:"hostId"`
	Kind       string `json:"kind"` // start | stdout | stderr | exit | error
	Data       string `json:"data"`
	ExitCode   int    `json:"exitCode"`
	DurationMs int64  `json:"durationMs"`
	Error      string `json:"error"`
}

// UploadEvent is one step of a batch upload.
type UploadEvent struct {
	HostID string `json:"hostId"`
	Kind   string `json:"kind"` // start | file | progress | done | error
	File   string `json:"file"`
	Index  int    `json:"index"`
	Total  int    `json:"total"`
	Sent   int64  `json:"sent"`
	Size   int64  `json:"size"`
	Error  string `json:"error"`
}

// FileEntry is a remote file or directory.
type FileEntry struct {
	Name      string    `json:"name"`
	Path      string    `json:"path"`
	Size      int64     `json:"size"`
	Mode      string    `json:"mode"`
	ModTime   time.Time `json:"modTime"`
	IsDir     bool      `json:"isDir"`
	IsSymlink bool      `json:"isSymlink"`
}

// Directory is a listing of a remote directory.
type Directory struct {
	Path    string      `json:"path"`
	Home    string      `json:"home"`
	Parent  string      `json:"parent"`
	Entries []FileEntry `json:"entries"`
}

// FileDocument is a remote text file opened in the built-in editor.
type FileDocument struct {
	Path     string    `json:"path"`
	Text     string    `json:"text"`
	Encoding string    `json:"encoding,omitempty"`
	Size     int64     `json:"size"`
	Mode     string    `json:"mode"`
	ModTime  time.Time `json:"modTime"`
	Revision string    `json:"revision"`
}

// UploadReport is what a single-host upload returns.
type UploadReport struct {
	Uploaded []string `json:"uploaded"`
	Failed   []string `json:"failed"`
}

// CommandResult is a single command's output.
type CommandResult struct {
	Output   string `json:"output"`
	Error    string `json:"error"`
	ExitCode int    `json:"exitCode"`
}
