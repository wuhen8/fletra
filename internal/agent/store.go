package agent

import (
	"github.com/wuhen8/fletra/internal/model"
	"github.com/wuhen8/fletra/internal/store"
)

// Store is the narrow persistence surface the agent hub needs. Keeping it an
// interface makes the MQTT/PTY logic testable without booting the whole app.
type Store interface {
	Settings() model.Settings
	SetSettings(model.Settings) error
	Vault() *store.Vault
	Host(id string) (model.HostConfig, error)
	HostByAgentID(agentID string) (model.HostConfig, bool)
	UpsertHost(host model.HostConfig) error
	UpdateHostMeta(id, name, group string) error
	AddGroup(name string) error
}
