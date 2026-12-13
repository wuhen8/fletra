package agent

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/wuhen8/fletra/internal/agentproto"
	"github.com/wuhen8/fletra/internal/hostproto"
	"github.com/wuhen8/fletra/internal/i18n"
	"github.com/wuhen8/fletra/internal/model"
	"github.com/wuhen8/fletra/internal/store"
)

type mqttClient interface {
	Connect() mqtt.Token
	Disconnect(quiesce uint)
	Subscribe(topic string, qos byte, callback mqtt.MessageHandler) mqtt.Token
	Publish(topic string, qos byte, retained bool, payload interface{}) mqtt.Token
	IsConnected() bool
}

// AgentHub owns the MQTT broker connection, the discovered agent cache and
// pending command requests. It is independent from the SSH Hub: a device can
// be managed over MQTT even though it has no SSH listener.
type AgentHub struct {
	store Store

	mu         sync.Mutex
	client     mqttClient
	state      string
	lastError  string
	closed     bool
	notifyFn   func(agentproto.AgentEvent)
	agents     map[string]*agentproto.AgentSnapshot
	waiters    map[string]chan agentproto.AgentCommandResult
	ptyShells  map[string]*AgentShell
	cmdShells  map[string]*AgentCommandShell
	tickerStop chan struct{}
	ensureMu   sync.Mutex
}

func NewAgentHub(store Store) *AgentHub {
	h := &AgentHub{
		store:      store,
		state:      "disabled",
		agents:     map[string]*agentproto.AgentSnapshot{},
		waiters:    map[string]chan agentproto.AgentCommandResult{},
		ptyShells:  map[string]*AgentShell{},
		cmdShells:  map[string]*AgentCommandShell{},
		tickerStop: make(chan struct{}),
	}
	go h.refreshLoop()
	return h
}

func (h *AgentHub) SetNotify(fn func(agentproto.AgentEvent)) {
	h.mu.Lock()
	h.notifyFn = fn
	h.mu.Unlock()
}

func (h *AgentHub) notify(ev agentproto.AgentEvent) {
	h.mu.Lock()
	fn := h.notifyFn
	h.mu.Unlock()
	if fn != nil {
		fn(ev)
	}
}

// Start connects to the broker when MQTT is enabled. It is safe to call on a
// disabled setup; the hub just reports "disabled".
func (h *AgentHub) Start() {
	h.mu.Lock()
	if h.closed || h.client != nil {
		h.mu.Unlock()
		return
	}
	settings := h.store.Settings()
	if !settings.MQTTEnabled {
		h.state = "disabled"
		h.lastError = ""
		h.mu.Unlock()
		h.notify(agentproto.AgentEvent{Kind: "broker"})
		return
	}
	h.mu.Unlock()

	if _, err := h.ensureMasterKey(); err != nil {
		h.fail(nil, err.Error())
		return
	}
	url := NormalizeBrokerURL(settings.MQTTBrokerURL)
	if url == "" {
		h.fail(nil, i18n.L("请先在设置中填写 MQTT Broker 地址"))
		return
	}
	opts, err := h.clientOptions(settings, url)
	if err != nil {
		h.fail(nil, err.Error())
		return
	}
	client := mqtt.NewClient(opts)
	h.mu.Lock()
	if h.closed || h.client != nil {
		h.mu.Unlock()
		return
	}
	h.client = client
	h.state = "connecting"
	h.lastError = ""
	h.mu.Unlock()
	h.notify(agentproto.AgentEvent{Kind: "broker"})

	go h.connect(client)
}

func (h *AgentHub) connect(client mqttClient) {
	token := client.Connect()
	if !token.WaitTimeout(12 * time.Second) {
		h.fail(client, i18n.L("MQTT 连接超时"))
		return
	}
	if err := token.Error(); err != nil {
		h.fail(client, err.Error())
	}
}

func (h *AgentHub) clientOptions(settings model.Settings, url string) (*mqtt.ClientOptions, error) {
	opts := mqtt.NewClientOptions().AddBroker(url)
	clientID := strings.TrimSpace(settings.MQTTClientID)
	if clientID == "" {
		clientID = "fletra-bastion-" + randomHex(6)
	}
	opts.SetClientID(clientID)
	if strings.TrimSpace(settings.MQTTUsername) != "" {
		opts.SetUsername(strings.TrimSpace(settings.MQTTUsername))
	}
	if password := h.store.Vault().Get(store.MQTTPasswordKey()); password != "" {
		opts.SetPassword(password)
	}
	opts.SetAutoReconnect(true)
	opts.SetConnectRetry(true)
	opts.SetConnectRetryInterval(5 * time.Second)
	opts.SetMaxReconnectInterval(30 * time.Second)
	opts.SetKeepAlive(60 * time.Second)
	opts.SetPingTimeout(10 * time.Second)
	opts.SetConnectTimeout(10 * time.Second)
	// Terminal input must arrive in order. The default is true, but state it
	// explicitly because one-shot commands used to disable ordering.
	opts.SetOrderMatters(true)
	opts.SetCleanSession(true)
	opts.SetOnConnectHandler(func(client mqtt.Client) { h.onConnect(client) })
	opts.SetConnectionLostHandler(func(client mqtt.Client, err error) {
		h.onConnectionLost(client, err)
	})
	if isTLSBrokerURL(url) {
		tlsConfig, err := mqttTLSConfig(settings)
		if err != nil {
			return nil, err
		}
		opts.SetTLSConfig(tlsConfig)
	}
	return opts, nil
}

func mqttTLSConfig(settings model.Settings) (*tls.Config, error) {
	cfg := &tls.Config{InsecureSkipVerify: settings.MQTTInsecureSkipVerify} //nolint:gosec -- explicit opt-in for self-signed brokers
	if path := strings.TrimSpace(settings.MQTTCACert); path != "" {
		data, err := os.ReadFile(store.ExpandHome(path))
		if err != nil {
			return nil, fmt.Errorf(i18n.L("读取 MQTT CA 证书失败：%w"), err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(data) {
			return nil, errors.New(i18n.L("MQTT CA 证书中没有有效的 PEM 证书"))
		}
		cfg.RootCAs = pool
	}
	return cfg, nil
}

func (h *AgentHub) onConnect(client mqtt.Client) {
	if !h.currentClient(client) {
		client.Disconnect(0)
		return
	}
	h.mu.Lock()
	h.state = "connected"
	h.lastError = ""
	h.mu.Unlock()
	h.notify(agentproto.AgentEvent{Kind: "broker"})
	for _, topic := range []string{
		agentproto.TopicPrefix + "/+/" + agentproto.TopicStatus,
		agentproto.TopicPrefix + "/+/" + agentproto.TopicRes,
		agentproto.TopicPrefix + "/+/" + agentproto.TopicPty,
	} {
		token := client.Subscribe(topic, 1, func(_ mqtt.Client, msg mqtt.Message) {
			h.onMessage(msg.Topic(), msg.Payload())
		})
		if !token.WaitTimeout(5*time.Second) || token.Error() != nil {
			h.fail(client, i18n.L("订阅 MQTT 主题失败：")+errorText(token.Error()))
			return
		}
	}
}

func (h *AgentHub) onConnectionLost(client mqtt.Client, err error) {
	if !h.currentClient(client) {
		return
	}
	h.mu.Lock()
	h.state = "error"
	h.lastError = errorText(err)
	for _, snap := range h.agents {
		snap.Online = false
	}
	h.mu.Unlock()
	h.closeAllPty(i18n.L("MQTT Broker 已断开"))
	h.notify(agentproto.AgentEvent{Kind: "broker"})
}

func (h *AgentHub) currentClient(client mqttClient) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.client == client
}

func (h *AgentHub) fail(client mqttClient, message string) {
	h.mu.Lock()
	if client != nil && h.client != client {
		h.mu.Unlock()
		return
	}
	h.state = "error"
	h.lastError = message
	if client != nil {
		h.client = nil
	}
	h.mu.Unlock()
	if client != nil {
		client.Disconnect(0)
	}
	h.notify(agentproto.AgentEvent{Kind: "broker"})
}

func (h *AgentHub) onMessage(topic string, payload []byte) {
	agentID, kind, ok := agentproto.ParseTopic(topic)
	if !ok {
		return
	}
	switch kind {
	case agentproto.TopicStatus:
		_ = h.ApplyStatus(agentID, payload)
	case agentproto.TopicRes:
		h.handleResult(payload)
	case agentproto.TopicPty:
		h.handlePtyOutput(agentID, payload)
	}
}

func (h *AgentHub) handleResult(payload []byte) {
	var res agentproto.AgentCommandResult
	if err := json.Unmarshal(payload, &res); err != nil || res.ID == "" {
		return
	}
	h.mu.Lock()
	ch := h.waiters[res.ID]
	if ch != nil {
		delete(h.waiters, res.ID)
	}
	h.mu.Unlock()
	if ch != nil {
		select {
		case ch <- res:
		default:
		}
	}
}

func (h *AgentHub) handlePtyOutput(topicAgentID string, payload []byte) {
	var out agentproto.AgentPtyOutput
	if err := json.Unmarshal(payload, &out); err != nil || strings.TrimSpace(out.Session) == "" {
		return
	}
	out.ID = agentproto.NormalizeAgentID(out.ID)
	if out.ID == "" {
		out.ID = agentproto.NormalizeAgentID(topicAgentID)
	}
	if agentproto.NormalizeAgentID(topicAgentID) != out.ID {
		return
	}
	h.mu.Lock()
	shell := h.ptyShells[out.Session]
	h.mu.Unlock()
	if shell == nil || shell.agentID != out.ID {
		return
	}
	if out.Closed {
		reason := strings.TrimSpace(out.Error)
		if reason == "" {
			reason = i18n.L("终端已结束")
		}
		shell.markClosed(reason)
		return
	}
	data, err := base64.StdEncoding.DecodeString(out.Data)
	if err != nil {
		shell.markClosed(i18n.L("Agent 返回了无法解析的终端数据"))
		return
	}
	shell.handleOutput(data)
}

func (h *AgentHub) removePtyShell(session string, shell *AgentShell) {
	h.mu.Lock()
	if h.ptyShells[session] == shell {
		delete(h.ptyShells, session)
	}
	h.mu.Unlock()
}

// OpenTerminal starts a signed PTY session on the agent. The session object is
// registered before the request is published, so output that races ahead of
// the open response is still collected in its backlog.
// OpenCommandTerminal returns the line-oriented Agent terminal. The UI does
// not inspect pty capability or pre-screen commands: each Enter is sent as one
// signed sys/<id>/cmd request, and the Agent decides what it supports. There is
// deliberately no local cwd or prompt state.
func (h *AgentHub) OpenCommandTerminal(agentID, hostID string) (*AgentCommandShell, error) {
	agentID = agentproto.NormalizeAgentID(agentID)
	if agentID == "" {
		return nil, errors.New(i18n.L("Agent ID 无效"))
	}
	h.mu.Lock()
	client := h.client
	state := h.state
	snap := h.agents[agentID]
	h.mu.Unlock()
	if client == nil || state != "connected" || !client.IsConnected() {
		return nil, errors.New(i18n.L("MQTT Broker 未连接"))
	}
	if snap == nil || !snap.Online {
		return nil, errors.New(i18n.L("Agent 当前离线，无法打开终端"))
	}
	shell := newAgentCommandShell(h, hostID, agentID, agentproto.NewSessionID())
	h.mu.Lock()
	h.cmdShells[shell.session] = shell
	h.mu.Unlock()
	return shell, nil
}

func (h *AgentHub) removeCommandShell(session string) {
	h.mu.Lock()
	delete(h.cmdShells, session)
	h.mu.Unlock()
}

func (h *AgentHub) OpenTerminal(ctx context.Context, agentID, hostID string, cols, rows int) (*AgentShell, error) {
	agentID = agentproto.NormalizeAgentID(agentID)
	if agentID == "" {
		return nil, errors.New(i18n.L("Agent ID 无效"))
	}
	if cols < 2 {
		cols = 80
	}
	if rows < 2 {
		rows = 24
	}
	h.mu.Lock()
	client := h.client
	state := h.state
	snap := h.agents[agentID]
	h.mu.Unlock()
	if client == nil || state != "connected" || !client.IsConnected() {
		return nil, errors.New(i18n.L("MQTT Broker 未连接"))
	}
	if snap == nil || !snap.Online {
		return nil, errors.New(i18n.L("Agent 当前离线，无法打开终端"))
	}
	if !snap.Status.Pty {
		return nil, errors.New(i18n.L("这个 Agent 还不支持交互终端；请更新 Agent 后重试"))
	}
	key, err := h.ensureMasterKey()
	if err != nil {
		return nil, err
	}
	session := agentproto.NewSessionID()
	shell := newAgentShell(h, hostID, agentID, session)
	req := agentproto.AgentCommandRequest{
		ID:      agentproto.NewCommandID(),
		Kind:    agentproto.PtyOpen,
		Session: session,
		Cols:    cols,
		Rows:    rows,
		Ts:      time.Now().Unix(),
		Nonce:   agentproto.NewNonce(),
	}
	req = agentproto.SignPtyCommand(key, req)
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	ch := make(chan agentproto.AgentCommandResult, 1)
	h.mu.Lock()
	h.ptyShells[session] = shell
	h.waiters[req.ID] = ch
	h.mu.Unlock()
	removeWaiter := func() {
		h.mu.Lock()
		delete(h.waiters, req.ID)
		h.mu.Unlock()
	}
	token := client.Publish(agentproto.Topic(agentID, agentproto.TopicCmd), 1, false, payload)
	if !token.WaitTimeout(5 * time.Second) {
		removeWaiter()
		shell.markClosed(i18n.L("打开 Agent 终端超时：MQTT Broker 没有响应"))
		return nil, errors.New(i18n.L("打开 Agent 终端超时：MQTT Broker 没有响应"))
	}
	if err := token.Error(); err != nil {
		removeWaiter()
		shell.markClosed(i18n.L("发送打开终端请求失败：") + err.Error())
		return nil, fmt.Errorf(i18n.L("发送打开终端请求失败：%w"), err)
	}
	openCtx := ctx
	var cancel context.CancelFunc
	if _, ok := openCtx.Deadline(); !ok {
		openCtx, cancel = context.WithTimeout(openCtx, 12*time.Second)
		defer cancel()
	}
	select {
	case <-openCtx.Done():
		removeWaiter()
		shell.markClosed(i18n.L("等待 Agent 打开终端超时"))
		return nil, errors.New(i18n.L("等待 Agent 打开终端超时"))
	case res := <-ch:
		if strings.TrimSpace(res.Error) != "" {
			shell.markClosed(res.Error)
			return nil, errors.New(res.Error)
		}
		if res.Kind != "" && res.Kind != agentproto.PtyOpenResult {
			shell.markClosed(i18n.L("Agent 返回了未知的终端响应"))
			return nil, errors.New(i18n.L("Agent 返回了未知的终端响应"))
		}
		if res.Session != "" && res.Session != session {
			shell.markClosed(i18n.L("Agent 返回的终端会话不匹配"))
			return nil, errors.New(i18n.L("Agent 返回的终端会话不匹配"))
		}
		shell.startSender()
		return shell, nil
	}
}

func (h *AgentHub) publishPtyRequest(agentID, session, kind string, data []byte, cols, rows int, seq uint64) error {
	agentID = agentproto.NormalizeAgentID(agentID)
	h.mu.Lock()
	client := h.client
	state := h.state
	h.mu.Unlock()
	if client == nil || state != "connected" || !client.IsConnected() {
		return errors.New(i18n.L("MQTT Broker 未连接"))
	}
	key, err := h.ensureMasterKey()
	if err != nil {
		return err
	}
	req := agentproto.AgentCommandRequest{
		ID:      agentproto.NewCommandID(),
		Kind:    kind,
		Session: session,
		Cols:    cols,
		Rows:    rows,
		Seq:     seq,
		Ts:      time.Now().Unix(),
		Nonce:   agentproto.NewNonce(),
	}
	if len(data) > 0 {
		req.Data = base64.StdEncoding.EncodeToString(data)
	}
	req = agentproto.SignPtyCommand(key, req)
	payload, err := json.Marshal(req)
	if err != nil {
		return err
	}
	token := client.Publish(agentproto.Topic(agentID, agentproto.TopicCmd), 1, false, payload)
	if !token.WaitTimeout(5 * time.Second) {
		return errors.New(i18n.L("发送终端数据超时"))
	}
	return token.Error()
}

// CloseTerminal closes every Agent terminal belonging to one host, both PTY
// and one-shot command sessions. The MQTT close request is sent asynchronously;
// a broker outage simply marks the local session closed.
func (h *AgentHub) CloseTerminal(hostID string) {
	h.mu.Lock()
	shells := make([]*AgentShell, 0)
	for _, shell := range h.ptyShells {
		if shell.hostID == hostID {
			shells = append(shells, shell)
		}
	}
	cmds := make([]*AgentCommandShell, 0)
	for _, shell := range h.cmdShells {
		if shell.hostID == hostID {
			cmds = append(cmds, shell)
		}
	}
	h.mu.Unlock()
	for _, shell := range shells {
		shell.Close()
	}
	for _, shell := range cmds {
		shell.Close()
	}
}

func (h *AgentHub) closeAllPty(reason string) {
	h.mu.Lock()
	shells := make([]*AgentShell, 0, len(h.ptyShells))
	for _, shell := range h.ptyShells {
		shells = append(shells, shell)
	}
	h.ptyShells = map[string]*AgentShell{}
	cmds := make([]*AgentCommandShell, 0, len(h.cmdShells))
	for _, shell := range h.cmdShells {
		cmds = append(cmds, shell)
	}
	h.cmdShells = map[string]*AgentCommandShell{}
	h.mu.Unlock()
	for _, shell := range shells {
		shell.markClosed(reason)
	}
	for _, shell := range cmds {
		shell.markClosed(reason)
	}
}

// ApplyStatus parses one sys/<id>/status payload and updates the cache and
// the auto-discovered host. It is exported as an internal method for tests.
func (h *AgentHub) ApplyStatus(topicAgentID string, payload []byte) error {
	var status agentproto.AgentStatusPayload
	if err := json.Unmarshal(payload, &status); err != nil {
		return fmt.Errorf(i18n.L("解析 Agent 状态失败：%w"), err)
	}
	status.ID = agentproto.NormalizeAgentID(status.ID)
	if status.ID == "" {
		status.ID = agentproto.NormalizeAgentID(topicAgentID)
	}
	if status.ID == "" || agentproto.NormalizeAgentID(topicAgentID) != status.ID {
		return errors.New(i18n.L("Agent 状态中的 ID 与主题不一致"))
	}
	if h.isIgnored(status.ID) {
		return nil
	}
	now := time.Now()
	h.mu.Lock()
	prev, ok := h.agents[status.ID]
	firstSeen := now
	if ok {
		firstSeen = prev.FirstSeen
		status = agentproto.MergeStatus(prev.Status, status)
	}
	snap := &agentproto.AgentSnapshot{
		AgentID:   status.ID,
		Online:    true,
		LastSeen:  now,
		FirstSeen: firstSeen,
		Status:    status,
	}
	h.agents[status.ID] = snap
	h.mu.Unlock()

	hostID, created := h.ensureAgentHost(status)
	h.notify(agentproto.AgentEvent{Kind: "status", AgentID: status.ID, HostID: hostID, NewHost: created})
	return nil
}

func (h *AgentHub) ensureAgentHost(status agentproto.AgentStatusPayload) (string, bool) {
	h.ensureMu.Lock()
	defer h.ensureMu.Unlock()
	if h.isIgnored(status.ID) {
		return "", false
	}
	if hc, ok := h.store.HostByAgentID(status.ID); ok {
		if status.LocalIP != "" && hc.Address != status.LocalIP && hostproto.IsAgent(hc.Protocol) {
			hc.Address = status.LocalIP
			store.Touch(&hc)
			if err := h.store.UpsertHost(hc); err == nil {
				return hc.ID, false
			}
		}
		return hc.ID, false
	}
	settings := h.store.Settings()
	group := store.NormalizeGroupName(settings.MQTTDefaultGroup)
	if group == "" {
		group = "mqtt_agents"
	}
	name := agentproto.DisplayName(status.ID)
	address := status.LocalIP
	if address == "" {
		address = status.PublicIPv4
	}
	now := time.Now()
	hc := model.HostConfig{
		ID:        agentproto.HostID(status.ID),
		Name:      name,
		Protocol:  model.ProtocolAgent,
		Address:   address,
		Port:      0,
		Group:     group,
		AuthMode:  model.AuthAuto,
		AgentID:   status.ID,
		Source:    "mqtt",
		CreatedAt: now,
		UpdatedAt: now,
	}
	if _, err := h.store.Host(hc.ID); err == nil {
		hc.ID = hc.ID + "_" + randomHex(3)
	}
	_ = h.store.AddGroup(group)
	if err := h.store.UpsertHost(hc); err != nil {
		h.fail(nil, i18n.L("保存自动发现的 Agent 失败：")+err.Error())
		return "", false
	}
	return hc.ID, true
}

func (h *AgentHub) isIgnored(agentID string) bool {
	agentID = agentproto.NormalizeAgentID(agentID)
	if agentID == "" {
		return false
	}
	for _, id := range h.store.Settings().MQTTIgnoredAgents {
		if agentproto.NormalizeAgentID(id) == agentID {
			return true
		}
	}
	return false
}

func (h *AgentHub) IgnoreAgent(agentID string) error {
	agentID = agentproto.NormalizeAgentID(agentID)
	if agentID == "" {
		return nil
	}
	settings := h.store.Settings()
	ignored := append([]string(nil), settings.MQTTIgnoredAgents...)
	for _, id := range ignored {
		if agentproto.NormalizeAgentID(id) == agentID {
			return nil
		}
	}
	settings.MQTTIgnoredAgents = append(ignored, agentID)
	if err := h.store.SetSettings(settings); err != nil {
		return err
	}
	// Keep the last snapshot: restoring the ignore list can then recreate the
	// host immediately instead of waiting for the next heartbeat.
	return nil
}

// RestoreIgnoredAgents clears the hide list and re-adds agents already in
// this process's cache. Agents that have not reported yet return on their next
// heartbeat.
func (h *AgentHub) RestoreIgnoredAgents() error {
	settings := h.store.Settings()
	settings.MQTTIgnoredAgents = nil
	if err := h.store.SetSettings(settings); err != nil {
		return err
	}
	h.mu.Lock()
	snaps := make([]agentproto.AgentSnapshot, 0, len(h.agents))
	for _, snap := range h.agents {
		snaps = append(snaps, *snap)
	}
	h.mu.Unlock()
	created := false
	for i := range snaps {
		if _, ok := h.ensureAgentHost(snaps[i].Status); ok {
			created = true
		}
	}
	if created {
		h.notify(agentproto.AgentEvent{Kind: "host"})
	}
	return nil
}

func (h *AgentHub) UpdateAgentMeta(hostID, name, group string) error {
	hc, err := h.store.Host(hostID)
	if err != nil {
		return err
	}
	if !hostproto.IsAgent(hc.Protocol) {
		return errors.New(i18n.L("这不是一个 Agent 主机"))
	}
	if group = store.NormalizeGroupName(group); group != "" {
		if err := h.store.AddGroup(group); err != nil {
			return err
		}
	}
	return h.store.UpdateHostMeta(hostID, name, group)
}

// Snapshot returns one agent's last state.
func (h *AgentHub) Snapshot(agentID string) (agentproto.AgentSnapshot, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	snap, ok := h.agents[agentproto.NormalizeAgentID(agentID)]
	if !ok || snap == nil {
		return agentproto.AgentSnapshot{}, false
	}
	return *snap, true
}

func (h *AgentHub) Agents() []agentproto.AgentSnapshot {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]agentproto.AgentSnapshot, 0, len(h.agents))
	for _, snap := range h.agents {
		out = append(out, *snap)
	}
	return out
}

func (h *AgentHub) BrokerState() agentproto.AgentBrokerState {
	h.mu.Lock()
	state := agentproto.AgentBrokerState{State: h.state, Error: h.lastError}
	ids := make([]string, 0, len(h.agents))
	for id := range h.agents {
		ids = append(ids, id)
	}
	h.mu.Unlock()
	for _, id := range ids {
		if !h.isIgnored(id) {
			state.AgentCount++
		}
	}
	return state
}

func (h *AgentHub) refreshLoop() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-h.tickerStop:
			return
		case <-ticker.C:
			h.refreshOnline()
		}
	}
}

func (h *AgentHub) refreshOnline() {
	now := time.Now()
	changed := false
	h.mu.Lock()
	for _, snap := range h.agents {
		if snap.Online && now.Sub(snap.LastSeen) > agentproto.OnlineWindow {
			snap.Online = false
			changed = true
		}
	}
	h.mu.Unlock()
	if changed {
		h.notify(agentproto.AgentEvent{Kind: "status"})
	}
}

// EnsureMasterKey returns the public key agents must put in
// AGENT_MASTER_PUBKEY, generating a keypair on first use.
func (h *AgentHub) EnsureMasterKey() (string, error) {
	key, err := h.ensureMasterKey()
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(key.Public().(ed25519.PublicKey)), nil
}

func (h *AgentHub) ensureMasterKey() (ed25519.PrivateKey, error) {
	vault := h.store.Vault()
	raw := vault.Get(store.MQTTMasterKeyKey())
	if raw != "" {
		key, err := parseAgentMasterKey(raw)
		if err != nil {
			// Never replace a damaged stored key silently: doing so would
			// invalidate every agent that still trusts the old public key.
			// The user can explicitly regenerate from the settings page.
			return nil, fmt.Errorf(i18n.L("Agent 主密钥无法解析，已拒绝自动更换：%w"), err)
		}
		return key, nil
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf(i18n.L("生成 Agent 主密钥失败：%w"), err)
	}
	_ = pub
	if err := vault.Set(store.MQTTMasterKeyKey(), hex.EncodeToString(priv)); err != nil {
		return nil, fmt.Errorf(i18n.L("保存 Agent 主密钥失败：%w"), err)
	}
	return priv, nil
}

// SetMasterKey imports an existing Ed25519 private key so Agents configured
// with its public key keep accepting requests. The input may be a 32-byte
// seed or a full 64-byte private key, encoded as hex.
func (h *AgentHub) SetMasterKey(raw string) (string, error) {
	key, err := parseAgentMasterKey(raw)
	if err != nil {
		return "", err
	}
	if err := h.store.Vault().Set(store.MQTTMasterKeyKey(), hex.EncodeToString(key)); err != nil {
		return "", fmt.Errorf(i18n.L("保存 Agent 主密钥失败：%w"), err)
	}
	return hex.EncodeToString(key.Public().(ed25519.PublicKey)), nil
}

func parseAgentMasterKey(raw string) (ed25519.PrivateKey, error) {
	cleaned := strings.TrimSpace(raw)
	if strings.HasPrefix(cleaned, "0x") || strings.HasPrefix(cleaned, "0X") {
		cleaned = cleaned[2:]
	}
	cleaned = strings.ReplaceAll(cleaned, " ", "")
	cleaned = strings.ReplaceAll(cleaned, "\n", "")
	cleaned = strings.ReplaceAll(cleaned, "\r", "")
	cleaned = strings.ReplaceAll(cleaned, "\t", "")
	data, err := hex.DecodeString(cleaned)
	if err != nil {
		return nil, errors.New(i18n.L("Agent 主密钥格式不正确：请输入十六进制私钥"))
	}
	switch len(data) {
	case ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(data), nil
	case ed25519.PrivateKeySize:
		seed := data[:ed25519.SeedSize]
		derived := ed25519.NewKeyFromSeed(seed)
		if !bytes.Equal(derived[ed25519.SeedSize:], data[ed25519.SeedSize:]) {
			return nil, errors.New(i18n.L("Agent 主密钥校验失败：私钥的后 32 字节与种子不匹配"))
		}
		return derived, nil
	default:
		return nil, errors.New(i18n.L("Agent 主密钥长度不正确：应为 64 或 128 个十六进制字符"))
	}
}

func (h *AgentHub) RegenerateMasterKey() (string, error) {
	if err := h.store.Vault().Delete(store.MQTTMasterKeyKey()); err != nil {
		return "", err
	}
	return h.EnsureMasterKey()
}

// SendCommand signs a request and waits for its sys/<id>/res response.
func (h *AgentHub) SendCommand(ctx context.Context, agentID, cmd string, timeoutSec int) (agentproto.AgentCommandResult, error) {
	agentID = agentproto.NormalizeAgentID(agentID)
	if agentID == "" {
		return agentproto.AgentCommandResult{}, errors.New(i18n.L("Agent ID 无效"))
	}
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return agentproto.AgentCommandResult{}, errors.New(i18n.L("命令不能为空"))
	}
	settings := h.store.Settings()
	if timeoutSec <= 0 {
		timeoutSec = settings.MQTTCommandTimeoutSec
	}
	if timeoutSec <= 0 {
		timeoutSec = 30
	}
	if timeoutSec > 3600 {
		timeoutSec = 3600
	}
	h.mu.Lock()
	client := h.client
	state := h.state
	snap := h.agents[agentID]
	h.mu.Unlock()
	if client == nil || state != "connected" || !client.IsConnected() {
		return agentproto.AgentCommandResult{}, errors.New(i18n.L("MQTT Broker 未连接"))
	}
	if snap == nil || !snap.Online {
		return agentproto.AgentCommandResult{}, errors.New(i18n.L("Agent 当前离线，无法发送命令"))
	}
	key, err := h.ensureMasterKey()
	if err != nil {
		return agentproto.AgentCommandResult{}, err
	}
	ts := time.Now().Unix()
	req := agentproto.AgentCommandRequest{
		ID:      agentproto.NewCommandID(),
		Cmd:     cmd,
		Timeout: timeoutSec,
		Ts:      ts,
		Nonce:   agentproto.NewNonce(),
	}
	req.Sign = agentproto.SignCommand(key, req)
	payload, err := json.Marshal(req)
	if err != nil {
		return agentproto.AgentCommandResult{}, err
	}
	ch := make(chan agentproto.AgentCommandResult, 1)
	h.mu.Lock()
	h.waiters[req.ID] = ch
	h.mu.Unlock()
	removeWaiter := func() {
		h.mu.Lock()
		delete(h.waiters, req.ID)
		h.mu.Unlock()
	}
	token := client.Publish(agentproto.Topic(agentID, agentproto.TopicCmd), 1, false, payload)
	if !token.WaitTimeout(5 * time.Second) {
		removeWaiter()
		return agentproto.AgentCommandResult{}, errors.New(i18n.L("发送命令超时：MQTT Broker 没有响应"))
	}
	if err := token.Error(); err != nil {
		removeWaiter()
		return agentproto.AgentCommandResult{}, fmt.Errorf(i18n.L("发送命令失败：%w"), err)
	}
	select {
	case <-ctx.Done():
		removeWaiter()
		return agentproto.AgentCommandResult{}, ctx.Err()
	case res := <-ch:
		if res.Error != "" && res.ExitCode != 0 {
			// The agent returns the command's own stderr as Error. Keep it in
			// the result; only transport errors become Go errors.
		}
		return res, nil
	}
}

func (h *AgentHub) Close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	close(h.tickerStop)
	client := h.client
	h.client = nil
	h.state = "disabled"
	waiters := h.waiters
	h.waiters = map[string]chan agentproto.AgentCommandResult{}
	h.mu.Unlock()
	h.closeAllPty(i18n.L("应用正在退出"))
	if client != nil {
		client.Disconnect(250)
	}
	for _, ch := range waiters {
		select {
		case ch <- agentproto.AgentCommandResult{Error: i18n.L("应用正在退出")}:
		default:
		}
	}
}

// Restart drops the broker connection and rebuilds it from current settings.
func (h *AgentHub) Restart() {
	h.stopClient()
	h.Start()
}

func (h *AgentHub) stopClient() {
	h.mu.Lock()
	client := h.client
	h.client = nil
	h.state = "connecting"
	h.lastError = ""
	for _, snap := range h.agents {
		snap.Online = false
	}
	h.mu.Unlock()
	h.closeAllPty(i18n.L("MQTT Broker 连接已重置"))
	if client != nil {
		client.Disconnect(0)
	}
}

func NormalizeBrokerURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	lower := strings.ToLower(raw)
	if !strings.Contains(lower, "://") {
		return "tcp://" + raw
	}
	if strings.HasPrefix(lower, "tls://") {
		return "ssl://" + raw[len("tls://"):]
	}
	if strings.HasPrefix(lower, "mqtts://") {
		return "ssl://" + raw[len("mqtts://"):]
	}
	return raw
}

func isTLSBrokerURL(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(lower, "ssl://") || strings.HasPrefix(lower, "wss://")
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// SetBrokerState updates the cached connection state without opening a broker
// connection. It is used by broker lifecycle code and UI test harnesses.
func (h *AgentHub) SetBrokerState(state, lastError string) {
	h.mu.Lock()
	h.state = state
	h.lastError = lastError
	h.mu.Unlock()
}
