package agent

import (
	"testing"
	"time"

	"github.com/wuhen8/fletra/internal/store"
)

func newAgentTestHub(t *testing.T) *AgentHub {
	t.Helper()
	st, err := store.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	hub := NewAgentHub(st)
	t.Cleanup(hub.Close)
	return hub
}

type fakeMQTTToken struct{}

func (fakeMQTTToken) Wait() bool                     { return true }
func (fakeMQTTToken) WaitTimeout(time.Duration) bool { return true }
func (fakeMQTTToken) Done() <-chan struct{}          { ch := make(chan struct{}); close(ch); return ch }
func (fakeMQTTToken) Error() error                   { return nil }
