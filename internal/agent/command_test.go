package agent

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"testing"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/wuhen8/fletra/internal/agentproto"
)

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
	hub := newAgentTestHub(t)
	id := "aabbcc112233"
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
	hub := newAgentTestHub(t)
	id := "aabbcc112233"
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
