package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

const (
	agentTopicPrefix = "sys"
	agentTopicCmd    = "cmd"
	agentTopicRes    = "res"
	agentTopicStatus = "status"
	agentTopicPty    = "pty"

	// An agent publishes a heartbeat every 10 seconds. Keep it online for
	// three missed heartbeats before showing it as offline.
	agentOnlineWindow = 35 * time.Second

	agentPtyOpen   = "open"
	agentPtyInput  = "input"
	agentPtyResize = "resize"
	agentPtyClose  = "close"

	agentPtyOpenResult = "pty_open"
)

// AgentStatusPayload is exactly the payload the uploaded MQTT agent sends on
// sys/<id>/status. Static fields are omitted after the first full report.
type AgentStatusPayload struct {
	ID         string  `json:"id"`
	Ts         int64   `json:"ts"`
	Uptime     int64   `json:"uptime_s"`
	CPUPercent float64 `json:"cpu_percent"`
	MemPercent float64 `json:"mem_percent"`
	LocalIP    string  `json:"local_ip"`
	PublicIPv4 string  `json:"public_ipv4"`
	PublicIPv6 string  `json:"public_ipv6"`
	OS         string  `json:"os,omitempty"`
	Arch       string  `json:"arch,omitempty"`
	CPUModel   string  `json:"cpu_model,omitempty"`
	CPUCores   int     `json:"cpu_cores,omitempty"`
	MemTotal   string  `json:"mem_total,omitempty"`
	Pty        bool    `json:"pty,omitempty"`
	Version    string  `json:"agent_version,omitempty"`
}

// AgentCommandRequest is the signed request accepted by the agent. The fields
// after Cmd are used by the interactive terminal protocol; an older agent
// simply ignores them and keeps accepting one-shot commands.
type AgentCommandRequest struct {
	ID      string `json:"id"`
	Cmd     string `json:"cmd"`
	Timeout int    `json:"timeout"`
	Ts      int64  `json:"ts"`
	Nonce   string `json:"nonce"`
	Sign    string `json:"sign"`

	Kind    string `json:"kind,omitempty"`
	Session string `json:"session,omitempty"`
	Data    string `json:"data,omitempty"`
	Cols    int    `json:"cols,omitempty"`
	Rows    int    `json:"rows,omitempty"`
	Seq     uint64 `json:"seq,omitempty"`
}

// AgentCommandResult is the response published by the agent on sys/<id>/res.
type AgentCommandResult struct {
	ID         string `json:"id"`
	Output     string `json:"output"`
	Error      string `json:"error"`
	ExitCode   int    `json:"code"`
	DurationMs int64  `json:"duration_ms"`
	Timestamp  int64  `json:"ts"`
	Kind       string `json:"kind,omitempty"`
	Session    string `json:"session,omitempty"`
}

// AgentPtyOutput is a terminal output chunk published on sys/<id>/pty.
// Data is base64 so raw control bytes survive JSON.
type AgentPtyOutput struct {
	ID      string `json:"id"`
	Session string `json:"session"`
	Seq     uint64 `json:"seq"`
	Data    string `json:"data,omitempty"`
	Closed  bool   `json:"closed,omitempty"`
	Error   string `json:"error,omitempty"`
	Ts      int64  `json:"ts"`
}

// AgentSnapshot is the latest state Fletra has for one auto-discovered agent.
type AgentSnapshot struct {
	AgentID   string             `json:"agentId"`
	Online    bool               `json:"online"`
	LastSeen  time.Time          `json:"lastSeen"`
	FirstSeen time.Time          `json:"firstSeen"`
	Status    AgentStatusPayload `json:"status"`
}

// AgentBrokerState reports the MQTT connection state to the UI.
type AgentBrokerState struct {
	State      string `json:"state"` // disabled | connecting | connected | error
	Error      string `json:"error"`
	AgentCount int    `json:"agentCount"`
	UpdatedAt  time.Time
}

// AgentEvent wakes the native UI after discovery or status changes.
type AgentEvent struct {
	Kind    string
	AgentID string
	HostID  string
	NewHost bool
}

func normalizeAgentID(v string) string {
	v = strings.TrimSpace(strings.ToLower(v))
	v = strings.ReplaceAll(v, ":", "")
	v = strings.ReplaceAll(v, "-", "")
	if v == "" {
		return ""
	}
	for _, r := range v {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			continue
		}
		return ""
	}
	return v
}

func agentHostID(agentID string) string {
	sum := sha256.Sum256([]byte(normalizeAgentID(agentID)))
	return "agent_" + hex.EncodeToString(sum[:])[:12]
}

func agentDisplayName(agentID string) string {
	id := normalizeAgentID(agentID)
	if len(id) > 6 {
		id = id[len(id)-6:]
	}
	if id == "" {
		return "Agent"
	}
	return "Agent " + id
}

func agentTopic(agentID, suffix string) string {
	return fmt.Sprintf("%s/%s/%s", agentTopicPrefix, normalizeAgentID(agentID), suffix)
}

func parseAgentTopic(topic string) (agentID, suffix string, ok bool) {
	parts := strings.Split(strings.TrimSpace(topic), "/")
	if len(parts) != 3 || parts[0] != agentTopicPrefix {
		return "", "", false
	}
	agentID = normalizeAgentID(parts[1])
	if agentID == "" {
		return "", "", false
	}
	switch parts[2] {
	case agentTopicStatus, agentTopicRes, agentTopicPty:
		return agentID, parts[2], true
	default:
		return "", "", false
	}
}

func agentSigningData(cmd string, ts int64, nonce string) string {
	return fmt.Sprintf("%s%d%s", cmd, ts, nonce)
}

func signAgentCommand(key ed25519.PrivateKey, req AgentCommandRequest) string {
	return hex.EncodeToString(ed25519.Sign(key, []byte(agentSigningData(req.Cmd, req.Ts, req.Nonce))))
}

// agentPtyRequestToken binds every functional field of a terminal request
// into the signed Cmd string. The common verifier still sees the original
// cmd+ts+nonce formula, so an old agent only needs the existing crypto code.
func agentPtyRequestToken(req AgentCommandRequest) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(req.Data)))
	return fmt.Sprintf("pty|%s|%s|%s|%d|%d|%d|%s",
		req.ID, req.Kind, req.Session, req.Seq, req.Cols, req.Rows, hex.EncodeToString(sum[:]))
}

func signAgentPtyCommand(key ed25519.PrivateKey, req AgentCommandRequest) AgentCommandRequest {
	req.Cmd = agentPtyRequestToken(req)
	req.Sign = signAgentCommand(key, req)
	return req
}

func newAgentSessionID() string {
	return "s_" + randomHex(10)
}

func verifyAgentCommand(pub ed25519.PublicKey, req AgentCommandRequest) bool {
	sig, err := hex.DecodeString(req.Sign)
	if err != nil {
		return false
	}
	return ed25519.Verify(pub, []byte(agentSigningData(req.Cmd, req.Ts, req.Nonce)), sig)
}

func newAgentCommandID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "c_" + hex.EncodeToString(b)
}

func newAgentNonce() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func mergeAgentStatus(prev AgentStatusPayload, next AgentStatusPayload) AgentStatusPayload {
	if next.ID == "" {
		next.ID = prev.ID
	}
	if next.OS == "" {
		next.OS = prev.OS
	}
	if next.Arch == "" {
		next.Arch = prev.Arch
	}
	if next.CPUModel == "" {
		next.CPUModel = prev.CPUModel
	}
	if next.CPUCores == 0 {
		next.CPUCores = prev.CPUCores
	}
	if next.MemTotal == "" {
		next.MemTotal = prev.MemTotal
	}
	if !next.Pty {
		next.Pty = prev.Pty
	}
	if next.Version == "" {
		next.Version = prev.Version
	}
	if next.LocalIP == "" {
		next.LocalIP = prev.LocalIP
	}
	if next.PublicIPv4 == "" {
		next.PublicIPv4 = prev.PublicIPv4
	}
	if next.PublicIPv6 == "" {
		next.PublicIPv6 = prev.PublicIPv6
	}
	return next
}
