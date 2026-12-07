package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/wuhen8/fletra/internal/agentproto"
)

type ptyTestClient struct {
	hub   *AgentHub
	mu    sync.Mutex
	reqs  []agentproto.AgentCommandRequest
	agent string
}

func (f *ptyTestClient) Connect() mqtt.Token     { return fakeMQTTToken{} }
func (f *ptyTestClient) Disconnect(quiesce uint) {}
func (f *ptyTestClient) Subscribe(topic string, qos byte, callback mqtt.MessageHandler) mqtt.Token {
	return fakeMQTTToken{}
}
func (f *ptyTestClient) IsConnected() bool { return true }
func (f *ptyTestClient) Publish(topic string, qos byte, retained bool, payload interface{}) mqtt.Token {
	raw, _ := payload.([]byte)
	var req agentproto.AgentCommandRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return fakeMQTTToken{}
	}
	f.mu.Lock()
	f.reqs = append(f.reqs, req)
	f.mu.Unlock()
	if req.Kind == agentproto.PtyOpen {
		f.hub.handleResult(mustJSON(agentproto.AgentCommandResult{
			ID: req.ID, Kind: agentproto.PtyOpenResult, Session: req.Session,
			ExitCode: 0, Timestamp: time.Now().Unix(),
		}))
	}
	if req.Kind == "" {
		out := "one-shot-ok\n"
		if req.Cmd == "ls-multiline" {
			out = "bin\nboot\ndev\n"
		}
		if strings.Contains(req.Cmd, "cd /tmp") && strings.HasSuffix(req.Cmd, "&& pwd") {
			out = "/tmp\n"
		}
		exitCode, errText := 0, ""
		if req.Cmd == "exit-fail" {
			out = "Object \".sb\" is unknown, try \"ip help\".\n"
			errText = "exit status 1"
			exitCode = 1
		}
		f.hub.handleResult(mustJSON(agentproto.AgentCommandResult{
			ID: req.ID, Output: out, Error: errText, ExitCode: exitCode, Timestamp: time.Now().Unix(),
		}))
	}
	return fakeMQTTToken{}
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func (f *ptyTestClient) requests() []agentproto.AgentCommandRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]agentproto.AgentCommandRequest(nil), f.reqs...)
}

func newPtyTestHub(t *testing.T) (*App, *ptyTestClient) {
	t.Helper()
	app, err := NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	id := "aabbcc112233"
	status := agentproto.AgentStatusPayload{
		ID: id, Ts: time.Now().Unix(), Uptime: 100, CPUPercent: 12, MemPercent: 30,
		LocalIP: "10.0.0.12", OS: "linux 6.1", Arch: "amd64", Pty: true, Version: "0.2.0",
	}
	if err := app.agents.applyStatusFor(id, mustJSON(status)); err != nil {
		t.Fatal(err)
	}
	client := &ptyTestClient{hub: app.agents, agent: id}
	app.agents.mu.Lock()
	app.agents.client = client
	app.agents.state = "connected"
	app.agents.mu.Unlock()
	return app, client
}

func TestAgentPtyTokenBindsEveryField(t *testing.T) {
	priv := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	pub := priv.Public().(ed25519.PublicKey)
	req := agentproto.AgentCommandRequest{
		ID: "c_1", Kind: agentproto.PtyInput, Session: "s_abc", Seq: 7,
		Data: base64.StdEncoding.EncodeToString([]byte("echo hi\n")),
		Ts:   time.Now().Unix(), Nonce: "n1",
	}
	req = agentproto.SignPtyCommand(priv, req)
	if !agentproto.VerifyCommand(pub, req) {
		t.Fatal("pty signature did not verify")
	}
	if req.Cmd != agentproto.PtyRequestToken(req) {
		t.Fatal("token differs from request fields")
	}
	tampered := req
	tampered.Data = base64.StdEncoding.EncodeToString([]byte("rm -rf /\n"))
	if tampered.Cmd == agentproto.PtyRequestToken(tampered) {
		t.Fatal("tampered pty data still matched the bound token")
	}
}

func TestAgentTerminalOpenInputOutputAndClose(t *testing.T) {
	app, client := newPtyTestHub(t)
	defer app.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	sh, err := app.agents.OpenTerminal(ctx, "aabbcc112233", "agent_test", 100, 30)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan []byte, 1)
	backlog := sh.AttachOutput(func(data []byte) {
		select {
		case got <- append([]byte(nil), data...):
		default:
		}
	})
	if len(backlog) != 0 {
		t.Fatalf("unexpected backlog: %q", backlog)
	}
	closed := make(chan string, 1)
	sh.SetClosed(func(reason string) { closed <- reason })

	if err := sh.Write([]byte("uname -a\r")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		reqs := client.requests()
		return len(reqs) >= 2 && reqs[len(reqs)-1].Kind == agentproto.PtyInput
	})
	reqs := client.requests()
	input := reqs[len(reqs)-1]
	if input.Seq != 1 {
		t.Fatalf("input seq = %d", input.Seq)
	}
	if input.Cmd != agentproto.PtyRequestToken(input) {
		t.Fatal("input token does not bind fields")
	}
	key, _ := app.agents.ensureMasterKey()
	if !agentproto.VerifyCommand(key.Public().(ed25519.PublicKey), input) {
		t.Fatal("input signature did not verify")
	}
	data, _ := base64.StdEncoding.DecodeString(input.Data)
	if string(data) != "uname -a\r" {
		t.Fatalf("input data = %q", data)
	}

	app.agents.handlePtyOutput("aabbcc112233", mustJSON(agentproto.AgentPtyOutput{
		ID: "aabbcc112233", Session: sh.ID(), Seq: 1,
		Data: base64.StdEncoding.EncodeToString([]byte("Linux edge\r\n")),
	}))
	select {
	case data := <-got:
		if string(data) != "Linux edge\r\n" {
			t.Fatalf("output = %q", data)
		}
	case <-time.After(time.Second):
		t.Fatal("terminal output callback was not called")
	}

	if err := sh.Resize(120, 40); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		reqs := client.requests()
		return len(reqs) >= 3 && reqs[len(reqs)-1].Kind == agentproto.PtyResize
	})
	sh.Close()
	select {
	case reason := <-closed:
		if reason == "" {
			t.Fatal("empty close reason")
		}
	case <-time.After(time.Second):
		t.Fatal("terminal did not close")
	}
	if !sh.Closed() {
		t.Fatal("terminal still reports open")
	}
}

func TestAgentTerminalUsesOneShotCommands(t *testing.T) {
	app, client := newPtyTestHub(t)
	defer app.Close()

	sh, err := app.agents.OpenCommandTerminal("aabbcc112233", "agent_test")
	if err != nil {
		t.Fatal(err)
	}
	defer sh.Close()
	if sh == nil {
		t.Fatal("Agent terminal is nil")
	}
	backlog := sh.AttachOutput(nil)
	if !strings.Contains(string(backlog), "$") {
		t.Fatalf("prompt missing: %q", backlog)
	}

	var mu sync.Mutex
	var got []byte
	sh.AttachOutput(func(data []byte) {
		mu.Lock()
		got = append(got, data...)
		mu.Unlock()
	})
	if err := sh.Write([]byte("ls -la\r")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return strings.Contains(string(got), "one-shot-ok")
	})
	reqs := client.requests()
	if len(reqs) == 0 || reqs[len(reqs)-1].Cmd != "ls -la" || reqs[len(reqs)-1].Kind != "" {
		t.Fatalf("one-shot request = %+v", reqs)
	}

	// No command blacklist: interactive programs are sent too and simply wait
	// for the Agent's response or timeout.
	if err := sh.Write([]byte("vim /etc/hosts\r")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		reqs := client.requests()
		return len(reqs) > 0 && reqs[len(reqs)-1].Cmd == "vim /etc/hosts"
	})

	// One-shot output has bare LF endings; the terminal needs CRLF or every
	// line starts where the previous one ended.
	if err := sh.Write([]byte("ls-multiline\r")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return strings.Contains(string(got), "bin\r\nboot\r\ndev\r\n")
	})
	if strings.Contains(string(got), "bin\nboot") {
		t.Fatal("multi-line output still uses bare LF endings")
	}
}

func TestAgentCommandShellDoesNotAddBusyNotice(t *testing.T) {
	sh := newAgentCommandShell(nil, "agent_test", "aabbcc112233", "sess")
	sh.busy = true
	out, run := sh.feedLocked([]byte("echo queued\r"))
	if run != "" {
		t.Fatalf("busy shell ran %q", run)
	}
	if strings.Contains(string(out), "请稍候") || strings.Contains(string(out), "无法中断") {
		t.Fatalf("custom busy notice leaked: %q", out)
	}
	out, _ = sh.feedLocked([]byte{0x03})
	if strings.Contains(string(out), "请等待完成") || strings.Contains(string(out), "无法中断") {
		t.Fatalf("custom interrupt notice leaked: %q", out)
	}
}

func TestAgentCommandTerminalClosesWhenBrokerDrops(t *testing.T) {
	app, _ := newPtyTestHub(t)
	defer app.Close()
	sh, err := app.agents.OpenCommandTerminal("aabbcc112233", "agent_test")
	if err != nil {
		t.Fatal(err)
	}
	closed := make(chan string, 1)
	sh.SetClosed(func(reason string) { closed <- reason })
	app.agents.closeAllPty("broker down")
	select {
	case reason := <-closed:
		if reason != "broker down" {
			t.Fatalf("reason = %q", reason)
		}
	case <-time.After(time.Second):
		t.Fatal("command terminal did not close on broker loss")
	}
}

func TestAgentTerminalClosesWhenBrokerDrops(t *testing.T) {
	app, _ := newPtyTestHub(t)
	defer app.Close()
	sh, err := app.agents.OpenTerminal(context.Background(), "aabbcc112233", "agent_test", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	closed := make(chan string, 1)
	sh.SetClosed(func(reason string) { closed <- reason })
	app.agents.closeAllPty("broker down")
	select {
	case reason := <-closed:
		if reason != "broker down" {
			t.Fatalf("reason = %q", reason)
		}
	case <-time.After(time.Second):
		t.Fatal("terminal did not close on broker loss")
	}
}

func waitFor(t *testing.T, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition was not met")
}
