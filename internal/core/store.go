package core

import (
	"os"

	"github.com/wuhen8/fletra/internal/migrate"
	"github.com/wuhen8/fletra/internal/store"
)

// Compatibility layer while the root package is being split. The real store
// and vault live in internal/store; these aliases keep UI call sites stable.

type Store = store.Store

type Vault = store.Vault

func OpenStore(dir string) (*Store, error) {
	s, err := store.OpenStore(dir)
	if err != nil {
		return nil, err
	}
	settings := s.Settings()
	if NormalizeTerminalSettings(&settings) {
		_ = s.SetSettings(settings)
	}
	flows := s.Orchestrations()
	if migrate.LegacyFlowInputs(flows, s.Dir()) {
		for _, f := range flows {
			_ = s.UpsertOrchestration(f)
		}
	}
	return s, nil
}

func defaultSettings() Settings { return store.DefaultSettings() }

func normalizeGroupName(name string) string { return store.NormalizeGroupName(name) }

func groupDisplayName(name string) string { return store.GroupDisplayName(name) }

func newHostID() string { return store.NewHostID() }

func newCommandBlockID() string { return store.NewCommandBlockID() }

func newOrchestrationID() string { return store.NewOrchestrationID() }

func newTaskID() string { return store.NewTaskID() }

func newCredentialID() string { return store.NewCredentialID() }

func hostPasswordKey(id string) string { return store.HostPasswordKey(id) }

func hostPassphraseKey(id string) string    { return store.HostPassphraseKey(id) }
func hostProxyPasswordKey(id string) string { return store.HostProxyPasswordKey(id) }

func hostRootPasswordKey(id string) string { return store.HostRootPasswordKey(id) }

func credentialPasswordKey(id string) string { return store.CredentialPasswordKey(id) }

func credentialPassphraseKey(id string) string { return store.CredentialPassphraseKey(id) }

func mqttPasswordKey() string { return store.MQTTPasswordKey() }

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	return store.WriteFileAtomic(path, data, mode)
}

func expandHome(p string) string { return store.ExpandHome(p) }

func uniqueStrings(in []string) []string { return store.UniqueStrings(in) }

func touch(h *HostConfig) { store.Touch(h) }

func cloneTask(t TaskConfig) TaskConfig { return store.CloneTask(t) }

func cloneOrchestration(o OrchestrationConfig) OrchestrationConfig {
	return store.CloneOrchestration(o)
}
