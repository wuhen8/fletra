package main

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/wuhen8/fletra/internal/agentproto"
)

func TestAgentProtocolHelpers(t *testing.T) {
	if got := agentproto.NormalizeAgentID("AA:BB:CC:11:22:33"); got != "aabbcc112233" {
		t.Fatalf("agentproto.NormalizeAgentID = %q", got)
	}
	if got := agentproto.NormalizeAgentID("aa-bb-cc-11-22-33"); got != "aabbcc112233" {
		t.Fatalf("agentproto.NormalizeAgentID dashed = %q", got)
	}
	if got := agentproto.NormalizeAgentID("aa:bb/cc"); got != "" {
		t.Fatalf("agentproto.NormalizeAgentID invalid = %q", got)
	}
	if !strings.HasPrefix(agentproto.HostID("AA:BB:CC:11:22:33"), "agent_") {
		t.Fatalf("agentproto.HostID = %q", agentproto.HostID("AA:BB:CC:11:22:33"))
	}
	if agentproto.HostID("aa:bb:cc:11:22:33") != agentproto.HostID("AABBCC112233") {
		t.Fatal("agentproto.HostID must be stable across MAC spellings")
	}
	if got := agentproto.DisplayName("AABBCC112233"); got != "Agent 112233" {
		t.Fatalf("agentproto.DisplayName = %q", got)
	}
	if got := agentproto.Topic("AABBCC112233", agentproto.TopicCmd); got != "sys/aabbcc112233/cmd" {
		t.Fatalf("agentproto.Topic = %q", got)
	}
	if id, kind, ok := agentproto.ParseTopic("sys/aabbcc112233/res"); !ok || id != "aabbcc112233" || kind != agentproto.TopicRes {
		t.Fatalf("agentproto.ParseTopic = %q %q %v", id, kind, ok)
	}
	if _, _, ok := agentproto.ParseTopic("sys/aabbcc112233/unknown"); ok {
		t.Fatal("unknown suffix must not parse")
	}
}

func TestAgentSignAndVerify(t *testing.T) {
	priv := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	req := agentproto.AgentCommandRequest{ID: "c_1", Cmd: "uname -a", Ts: time.Now().Unix(), Nonce: "n1"}
	req.Sign = agentproto.SignCommand(priv, req)
	if !agentproto.VerifyCommand(priv.Public().(ed25519.PublicKey), req) {
		t.Fatal("signature did not verify")
	}
	req.Cmd = "uname -a; reboot"
	if agentproto.VerifyCommand(priv.Public().(ed25519.PublicKey), req) {
		t.Fatal("tampered command verified")
	}
}

func TestMergeAgentStatusKeepsStaticFields(t *testing.T) {
	prev := agentproto.AgentStatusPayload{
		ID: "aabbcc112233", OS: "linux 6.1", Arch: "arm64", CPUModel: "Cortex-A76", CPUCores: 8,
		MemTotal: "8.0 GB", LocalIP: "10.0.0.12", PublicIPv4: "1.2.3.4", PublicIPv6: "2001:db8::1",
	}
	next := agentproto.AgentStatusPayload{ID: prev.ID, CPUPercent: 12.5, MemPercent: 33.0, Uptime: 120, LocalIP: "10.0.0.13"}
	got := agentproto.MergeStatus(prev, next)
	if got.OS != prev.OS || got.Arch != prev.Arch || got.CPUModel != prev.CPUModel || got.CPUCores != prev.CPUCores || got.MemTotal != prev.MemTotal {
		t.Fatalf("static fields were lost: %+v", got)
	}
	if got.LocalIP != "10.0.0.13" || got.CPUPercent != 12.5 || got.MemPercent != 33.0 || got.Uptime != 120 {
		t.Fatalf("dynamic fields were not applied: %+v", got)
	}
	if got.PublicIPv4 != prev.PublicIPv4 || got.PublicIPv6 != prev.PublicIPv6 {
		t.Fatalf("network fields were lost: %+v", got)
	}
}

func TestAgentStatusCreatesAndUpdatesHost(t *testing.T) {
	app, err := NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	id := "aabbcc112233"
	first := agentproto.AgentStatusPayload{
		ID: id, Ts: time.Now().Unix(), Uptime: 10, CPUPercent: 1.5, MemPercent: 20,
		LocalIP: "10.0.0.12", PublicIPv4: "1.2.3.4", OS: "linux 6.1", Arch: "amd64",
		CPUModel: "Ryzen 7", CPUCores: 8, MemTotal: "16.0 GB",
	}
	raw, _ := json.Marshal(first)
	if err := app.agents.applyStatusFor(id, raw); err != nil {
		t.Fatal(err)
	}
	host, err := app.store.Host(agentproto.HostID(id))
	if err != nil {
		t.Fatal("Agent host was not created")
	}
	if host.Protocol != ProtocolAgent || host.AgentID != id {
		t.Fatalf("unexpected host: %+v", host)
	}
	if host.Group != "mqtt_agents" || host.Address != "10.0.0.12" || host.Port != 0 {
		t.Fatalf("unexpected discovered host: %+v", host)
	}
	if snap, ok := app.agents.Snapshot(id); !ok || !snap.Online || snap.Status.CPUModel != "Ryzen 7" {
		t.Fatalf("unexpected snapshot: %+v %v", snap, ok)
	}

	second := agentproto.AgentStatusPayload{ID: id, Ts: time.Now().Unix(), Uptime: 20, CPUPercent: 2.5, MemPercent: 30, LocalIP: "10.0.0.13"}
	raw, _ = json.Marshal(second)
	if err := app.agents.applyStatusFor(id, raw); err != nil {
		t.Fatal(err)
	}
	host, _ = app.store.Host(agentproto.HostID(id))
	if host.Address != "10.0.0.13" {
		t.Fatalf("address was not updated: %+v", host)
	}
	if snap, _ := app.agents.Snapshot(id); snap.Status.CPUModel != "Ryzen 7" || snap.Status.MemTotal != "16.0 GB" {
		t.Fatalf("static fields not merged: %+v", snap.Status)
	}
}

func TestAgentStatusRejectsMismatchedID(t *testing.T) {
	app, err := NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	raw, _ := json.Marshal(agentproto.AgentStatusPayload{ID: "deadbeef0001"})
	if err := app.agents.applyStatusFor("aabbcc112233", raw); err == nil {
		t.Fatal("mismatched Agent ID was accepted")
	}
}

func TestAgentIgnoredStatusDoesNotCreateHost(t *testing.T) {
	app, err := NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	id := "aabbcc112233"
	settings := app.store.Settings()
	settings.MQTTIgnoredAgents = []string{id}
	if err := app.store.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(agentproto.AgentStatusPayload{ID: id, LocalIP: "10.0.0.12"})
	if err := app.agents.applyStatusFor(id, raw); err != nil {
		t.Fatal(err)
	}
	if _, err := app.store.Host(agentproto.HostID(id)); err == nil {
		t.Fatal("ignored Agent created a host")
	}
	if _, ok := app.agents.Snapshot(id); ok {
		t.Fatal("ignored Agent was cached")
	}
}

func TestAgentRestoreRecreatesHiddenHost(t *testing.T) {
	app, err := NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	id := "aabbcc112233"
	raw, _ := json.Marshal(agentproto.AgentStatusPayload{ID: id, LocalIP: "10.0.0.12", CPUPercent: 2})
	if err := app.agents.applyStatusFor(id, raw); err != nil {
		t.Fatal(err)
	}
	host, err := app.store.Host(agentproto.HostID(id))
	if err != nil {
		t.Fatal("host was not created")
	}
	if err := app.agents.IgnoreAgent(id); err != nil {
		t.Fatal(err)
	}
	if err := app.store.DeleteHost(host.ID); err != nil {
		t.Fatal(err)
	}
	if err := app.agents.RestoreIgnoredAgents(); err != nil {
		t.Fatal(err)
	}
	again, err := app.store.Host(agentproto.HostID(id))
	if err != nil || again.AgentID != id || again.Address != "10.0.0.12" {
		t.Fatalf("restored host = %+v %v", again, err)
	}
	if settings := app.store.Settings(); len(settings.MQTTIgnoredAgents) != 0 {
		t.Fatalf("ignore list was not cleared: %v", settings.MQTTIgnoredAgents)
	}
}

func TestAgentMasterKeyStableAndRegenerated(t *testing.T) {
	app, err := NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	pub1, err := app.agents.EnsureMasterKey()
	if err != nil {
		t.Fatal(err)
	}
	pub2, err := app.agents.EnsureMasterKey()
	if err != nil {
		t.Fatal(err)
	}
	if pub1 == "" || pub1 != pub2 || len(pub1) != ed25519.PublicKeySize*2 {
		t.Fatalf("public key = %q / %q", pub1, pub2)
	}
	pub3, err := app.agents.RegenerateMasterKey()
	if err != nil {
		t.Fatal(err)
	}
	if pub3 == pub1 || len(pub3) != ed25519.PublicKeySize*2 {
		t.Fatalf("regenerated public key = %q", pub3)
	}
}

func TestAgentMasterKeyManualImport(t *testing.T) {
	app, err := NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	seed := []byte("0123456789abcdef0123456789abcdef")
	priv := ed25519.NewKeyFromSeed(seed)
	wantPub := hex.EncodeToString(priv.Public().(ed25519.PublicKey))

	// 32-byte seed with whitespace and an 0x prefix.
	input := "0x" + hex.EncodeToString(seed[:16]) + " " + hex.EncodeToString(seed[16:])
	pub, err := app.agents.SetMasterKey(input)
	if err != nil {
		t.Fatal(err)
	}
	if pub != wantPub {
		t.Fatalf("imported seed public key = %q, want %q", pub, wantPub)
	}
	gotPub, err := app.agents.EnsureMasterKey()
	if err != nil {
		t.Fatal(err)
	}
	if gotPub != wantPub {
		t.Fatalf("stored key public = %q, want %q", gotPub, wantPub)
	}
	stored, err := app.agents.ensureMasterKey()
	if err != nil {
		t.Fatal(err)
	}
	req := agentproto.AgentCommandRequest{Cmd: "uname -a", Ts: time.Now().Unix(), Nonce: "test-nonce"}
	req.Sign = agentproto.SignCommand(stored, req)
	if !agentproto.VerifyCommand(priv.Public().(ed25519.PublicKey), req) {
		t.Fatal("a command signed with the imported key is not accepted by the old public key")
	}

	// A full 64-byte private key is accepted too.
	priv2 := ed25519.NewKeyFromSeed([]byte("fedcba9876543210fedcba9876543210"))
	if pub, err := app.agents.SetMasterKey(hex.EncodeToString(priv2)); err != nil {
		t.Fatal(err)
	} else if pub != hex.EncodeToString(priv2.Public().(ed25519.PublicKey)) {
		t.Fatalf("full private key public = %q", pub)
	}

	if _, err := app.agents.SetMasterKey("not-a-key"); err == nil {
		t.Fatal("invalid key was accepted")
	}
	broken := append([]byte(nil), priv...)
	broken[len(broken)-1] ^= 0xff
	if _, err := app.agents.SetMasterKey(hex.EncodeToString(broken)); err == nil {
		t.Fatal("private key with a mismatched public half was accepted")
	}
}

type fakeMQTTToken struct{}

func (fakeMQTTToken) Wait() bool                     { return true }
func (fakeMQTTToken) WaitTimeout(time.Duration) bool { return true }
func (fakeMQTTToken) Done() <-chan struct{}          { ch := make(chan struct{}); close(ch); return ch }
func (fakeMQTTToken) Error() error                   { return nil }

type fakeMQTTClient struct {
	hub      *AgentHub
	topic    string
	sigValid bool
	lastReq  agentproto.AgentCommandRequest
}

func (f *fakeMQTTClient) Connect() mqtt.Token     { return fakeMQTTToken{} }
func (f *fakeMQTTClient) Disconnect(quiesce uint) {}
func (f *fakeMQTTClient) Subscribe(topic string, qos byte, callback mqtt.MessageHandler) mqtt.Token {
	return fakeMQTTToken{}
}
func (f *fakeMQTTClient) IsConnected() bool { return true }
func (f *fakeMQTTClient) Publish(topic string, qos byte, retained bool, payload interface{}) mqtt.Token {
	f.topic = topic
	raw, _ := payload.([]byte)
	var req agentproto.AgentCommandRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return fakeMQTTToken{}
	}
	f.lastReq = req
	key, err := f.hub.ensureMasterKey()
	if err == nil {
		f.sigValid = agentproto.VerifyCommand(key.Public().(ed25519.PublicKey), req)
	}
	result, _ := json.Marshal(agentproto.AgentCommandResult{ID: req.ID, Output: "hello\n", ExitCode: 0, DurationMs: 5})
	f.hub.handleResult(result)
	return fakeMQTTToken{}
}

func TestAgentSendCommandSignsAndReceives(t *testing.T) {
	app, err := NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	id := "aabbcc112233"
	hub := app.agents
	fake := &fakeMQTTClient{hub: hub}
	hub.mu.Lock()
	hub.client = fake
	hub.state = "connected"
	hub.agents[id] = &agentproto.AgentSnapshot{AgentID: id, Online: true, LastSeen: time.Now(), Status: agentproto.AgentStatusPayload{ID: id}}
	hub.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := hub.SendCommand(ctx, id, "echo hello", 5)
	if err != nil {
		t.Fatal(err)
	}
	if res.Output != "hello\n" || res.ExitCode != 0 {
		t.Fatalf("result = %+v", res)
	}
	if fake.topic != agentproto.Topic(id, agentproto.TopicCmd) {
		t.Fatalf("topic = %q", fake.topic)
	}
	if fake.lastReq.Cmd != "echo hello" || fake.lastReq.Timeout != 5 {
		t.Fatalf("request = %+v", fake.lastReq)
	}
	if !fake.sigValid {
		t.Fatal("published command was not signed correctly")
	}
}

func TestAgentSendCommandOffline(t *testing.T) {
	app, err := NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	id := "aabbcc112233"
	hub := app.agents
	hub.mu.Lock()
	hub.client = &fakeMQTTClient{hub: hub}
	hub.state = "connected"
	hub.agents[id] = &agentproto.AgentSnapshot{AgentID: id, Online: false, Status: agentproto.AgentStatusPayload{ID: id}}
	hub.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := hub.SendCommand(ctx, id, "uptime", 5); err == nil {
		t.Fatal("offline Agent accepted a command")
	}
}

func TestAgentBrokerURLNormalization(t *testing.T) {
	cases := map[string]string{
		"":                                "",
		"broker.example.com:1883":         "tcp://broker.example.com:1883",
		"tcp://broker.example.com:1883":   "tcp://broker.example.com:1883",
		"tls://broker.example.com:8883":   "ssl://broker.example.com:8883",
		"mqtts://broker.example.com:8883": "ssl://broker.example.com:8883",
		"ssl://broker.example.com:8883":   "ssl://broker.example.com:8883",
		"wss://broker.example.com/mqtt":   "wss://broker.example.com/mqtt",
	}
	for in, want := range cases {
		if got := normalizeBrokerURL(in); got != want {
			t.Fatalf("normalizeBrokerURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAgentHostNameAndGroupSurviveStatus(t *testing.T) {
	app, err := NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	id := "aabbcc112233"
	raw, _ := json.Marshal(agentproto.AgentStatusPayload{ID: id, LocalIP: "10.0.0.12", CPUPercent: 1})
	if err := app.agents.applyStatusFor(id, raw); err != nil {
		t.Fatal(err)
	}
	host, err := app.store.Host(agentproto.HostID(id))
	if err != nil {
		t.Fatal(err)
	}
	if err := app.agents.UpdateAgentMeta(host.ID, "edge-01", "edge"); err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(agentproto.AgentStatusPayload{ID: id, LocalIP: "10.0.0.13", CPUPercent: 2})
	if err := app.agents.applyStatusFor(id, raw); err != nil {
		t.Fatal(err)
	}
	host, err = app.store.Host(agentproto.HostID(id))
	if err != nil {
		t.Fatal(err)
	}
	if host.Name != "edge-01" || host.Group != "edge" || host.Address != "10.0.0.13" {
		t.Fatalf("metadata was overwritten: %+v", host)
	}
	groups := app.store.Groups()
	hasMQTT, hasEdge := false, false
	for _, g := range groups {
		if g == "mqtt_agents" {
			hasMQTT = true
		}
		if g == "edge" {
			hasEdge = true
		}
	}
	if !hasMQTT || !hasEdge {
		t.Fatalf("groups = %v", groups)
	}
}

func TestMQTTAgentSettingsPersist(t *testing.T) {
	dir := t.TempDir()
	app, err := NewApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	settings := app.store.Settings()
	settings.MQTTEnabled = true
	settings.MQTTBrokerURL = "broker.example.com:1883"
	settings.MQTTClientID = "fletra-test"
	settings.MQTTUsername = "u"
	settings.MQTTCommandTimeoutSec = 45
	settings.MQTTDefaultGroup = "edge"
	settings.MQTTIgnoredAgents = []string{"aabbcc112233"}
	if err := app.store.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	app.Close()

	app2, err := NewApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer app2.Close()
	got := app2.store.Settings()
	if !got.MQTTEnabled || got.MQTTBrokerURL != "broker.example.com:1883" || got.MQTTClientID != "fletra-test" || got.MQTTUsername != "u" || got.MQTTCommandTimeoutSec != 45 || got.MQTTDefaultGroup != "edge" {
		t.Fatalf("settings did not persist: %+v", got)
	}
	if len(got.MQTTIgnoredAgents) != 1 || got.MQTTIgnoredAgents[0] != "aabbcc112233" {
		t.Fatalf("ignored Agents did not persist: %v", got.MQTTIgnoredAgents)
	}
}

func TestSaveMQTTSettingsFromDesk(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.settings.MQTTEnabled = false
	d.settings.MQTTBrokerURL = "broker.example.com:1883"
	d.settings.MQTTCommandTimeoutSec = 0
	d.settings.MQTTDefaultGroup = ""
	d.mqttPassword = "top-secret"
	if !d.saveSettings(true) {
		t.Fatalf("saveSettings failed: %s", d.settingsErr)
	}
	got := d.app.store.Settings()
	if got.MQTTBrokerURL != "tcp://broker.example.com:1883" {
		t.Fatalf("broker URL = %q", got.MQTTBrokerURL)
	}
	if got.MQTTCommandTimeoutSec != 30 || got.MQTTDefaultGroup != "mqtt_agents" {
		t.Fatalf("defaults were not applied: %+v", got)
	}
	if !d.app.store.Vault().Has(mqttPasswordKey()) {
		t.Fatal("MQTT password was not saved")
	}
	if d.mqttPassword != "" {
		t.Fatal("password field was not cleared")
	}

	// A hide list written by AgentHub must survive a settings save from a
	// page whose MQTT form fields are otherwise unchanged.
	settings := d.app.store.Settings()
	settings.MQTTIgnoredAgents = []string{"aabbcc112233"}
	if err := d.app.store.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	d.settings.MQTTIgnoredAgents = nil
	if !d.saveSettings(true) {
		t.Fatalf("saveSettings failed: %s", d.settingsErr)
	}
	if got := d.app.store.Settings().MQTTIgnoredAgents; len(got) != 1 || got[0] != "aabbcc112233" {
		t.Fatalf("ignore list was overwritten: %v", got)
	}

	d.mqttClearPassword = true
	if !d.saveSettings(true) {
		t.Fatalf("saveSettings failed: %s", d.settingsErr)
	}
	if d.app.store.Vault().Has(mqttPasswordKey()) {
		t.Fatal("MQTT password was not cleared")
	}
}

func TestAgentOutputForDisplay(t *testing.T) {
	if got := agentOutputForDisplay("short"); got != "short" {
		t.Fatalf("short output = %q", got)
	}
	long := strings.Repeat("a", 60000)
	got := agentOutputForDisplay(long)
	if len([]rune(got)) > 50100 || !strings.Contains(got, "截断") {
		t.Fatalf("long output was not truncated: %d", len([]rune(got)))
	}
}
