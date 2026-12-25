package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRestoreIgnoredAgentsPreservesSettingsDraft(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	stored := d.app.Store.Settings()
	stored.MQTTIgnoredAgents = []string{"agent-old"}
	if err := d.app.Store.SetSettings(stored); err != nil {
		t.Fatal(err)
	}
	d.openSettings()
	d.setSettingsTab("agent")
	tt := ui.NewTester(d.rootView, 1358, 2600)
	frameT(d, tt)
	d.settings.MQTTBrokerURL = "tcp://draft.example:1883"
	if err := clickT(d, tt, "恢复所有已忽略 Agent"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := d.settings.MQTTBrokerURL; got != "tcp://draft.example:1883" {
		t.Fatalf("restoring ignored agents overwrote settings draft: %q", got)
	}
	if len(d.settings.MQTTIgnoredAgents) != 0 {
		t.Fatalf("ignored agents after restore = %v, want empty", d.settings.MQTTIgnoredAgents)
	}
	if len(d.app.Store.Settings().MQTTIgnoredAgents) != 0 {
		t.Fatal("ignored agents were not cleared from storage")
	}
}
