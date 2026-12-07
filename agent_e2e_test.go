package main

import (
	"bytes"
	"context"
	"github.com/wuhen8/fletra/internal/agentproto"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestAgentTerminalEndToEnd runs the real agent binary against a real MQTT
// broker. It is opt-in so the normal test suite does not require a broker:
//
//	FLETRA_E2E_BROKER=tcp://127.0.0.1:18831 \
//	FLETRA_E2E_AGENT=/path/to/fletra-agent go test -run TestAgentTerminalEndToEnd .
func TestAgentTerminalEndToEnd(t *testing.T) {
	broker := strings.TrimSpace(os.Getenv("FLETRA_E2E_BROKER"))
	agentBin := strings.TrimSpace(os.Getenv("FLETRA_E2E_AGENT"))
	if broker == "" || agentBin == "" {
		t.Skip("set FLETRA_E2E_BROKER and FLETRA_E2E_AGENT to run the real broker test")
	}
	if _, err := os.Stat(agentBin); err != nil {
		t.Fatal(err)
	}

	app, err := NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	settings := app.store.Settings()
	settings.MQTTEnabled = true
	settings.MQTTBrokerURL = broker
	settings.MQTTCommandTimeoutSec = 8
	if err := app.store.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	pub, err := app.agents.EnsureMasterKey()
	if err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(t.TempDir(), "agent.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer logFile.Close()
	agent := exec.Command(agentBin)
	agent.Env = append(os.Environ(),
		"MQTT_BROKER_URL="+broker,
		"AGENT_MASTER_PUBKEY="+pub,
		"MQTT_CMD_TIMEOUT=8s",
	)
	agent.Stdout = logFile
	agent.Stderr = logFile
	if err := agent.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = agent.Process.Kill()
		_, _ = agent.Process.Wait()
	}()
	app.agents.Start()

	var snap agentproto.AgentSnapshot
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		list := app.agents.Agents()
		if len(list) == 1 && list[0].Online && list[0].Status.Pty {
			snap = list[0]
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if snap.AgentID == "" {
		data, _ := os.ReadFile(logPath)
		t.Fatalf("agent was not discovered; log:\n%s", data)
	}
	hc, ok := app.store.HostByAgentID(snap.AgentID)
	if !ok {
		t.Fatalf("agent host was not created")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	shell, err := app.agents.OpenTerminal(ctx, snap.AgentID, hc.ID, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer shell.Close()
	var mu sync.Mutex
	var output bytes.Buffer
	shell.AttachOutput(func(data []byte) {
		mu.Lock()
		output.Write(data)
		mu.Unlock()
	})
	if err := shell.Write([]byte("cd /tmp && printf 'fletra-e2e-ok %s\\n' \"$PWD\"\n")); err != nil {
		t.Fatal(err)
	}
	if err := shell.Resize(100, 30); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		got := output.String()
		mu.Unlock()
		if strings.Contains(got, "fletra-e2e-ok /tmp") {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	mu.Lock()
	got := output.String()
	mu.Unlock()
	data, _ := os.ReadFile(logPath)
	t.Fatalf("terminal output did not contain marker: %q\nagent log:\n%s", got, data)
}
