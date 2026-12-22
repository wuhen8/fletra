package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/wuhen8/fletra/internal/agentproto"
	"github.com/wuhen8/fletra/internal/hostproto"
	"github.com/wuhen8/fletra/internal/i18n"
	"github.com/wuhen8/fletra/internal/model"
	"github.com/wuhen8/fletra/internal/theme"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Store keeps the app's configuration and its encrypted credentials.
type Store struct {
	dir   string
	mu    sync.RWMutex
	cfg   model.Config
	vault *Vault
	// temp holds hosts that belong to a local terminal's ssh command. They
	// are deliberately outside cfg.Hosts so they never show in the host list
	// or get written to config.json.
	temp map[string]tempHostRecord
}

type tempHostRecord struct {
	host       model.HostConfig
	password   string
	passphrase string
	control    string
}

// OpenStore loads config.json and the vault from dir, creating both when
// missing.
func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf(i18n.L("创建数据目录失败：%w"), err)
	}
	v, err := openVault(filepath.Join(dir, "vault.bin"), filepath.Join(dir, "vault.key"))
	if err != nil {
		return nil, err
	}
	s := &Store{dir: dir, vault: v, temp: map[string]tempHostRecord{}}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(filepath.Join(s.dir, "config.json"))
	if err != nil {
		if os.IsNotExist(err) {
			s.cfg = model.Config{Settings: DefaultSettings(), KnownHosts: map[string]string{}, Groups: []string{"ssh_config"}}
			return s.save()
		}
		return err
	}
	var cfg model.Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf(i18n.L("读取配置失败：%w"), err)
	}
	if cfg.KnownHosts == nil {
		cfg.KnownHosts = map[string]string{}
	}
	s.cfg = cfg
	changed := false
	def := DefaultSettings()
	if s.cfg.Settings.Concurrency <= 0 {
		s.cfg.Settings.Concurrency = def.Concurrency
		changed = true
	}
	if s.cfg.Settings.ConnectTimeoutSec <= 0 {
		s.cfg.Settings.ConnectTimeoutSec = def.ConnectTimeoutSec
		changed = true
	}
	if s.cfg.Settings.TerminalView != "tabs" && s.cfg.Settings.TerminalView != "tiles" {
		s.cfg.Settings.TerminalView = def.TerminalView
		changed = true
	}

	if s.cfg.Settings.Language == "" {
		s.cfg.Settings.Language = def.Language
		changed = true
	} else if normalized := i18n.NormalizeLanguage(s.cfg.Settings.Language); normalized != s.cfg.Settings.Language {
		s.cfg.Settings.Language = normalized
		changed = true
	}
	if normalized := theme.NormalizeMode(s.cfg.Settings.Theme); normalized != s.cfg.Settings.Theme {
		s.cfg.Settings.Theme = normalized
		changed = true
	}
	if s.cfg.Settings.SSHConfigGroup == "" {
		s.cfg.Settings.SSHConfigGroup = "ssh_config"
		changed = true
	}
	// A profile copied from MySSH may still carry the old default log
	// filename. Keep the user's naming pattern but move it to Fletra.
	if strings.HasPrefix(s.cfg.Settings.LogFileName, "myssh-") {
		s.cfg.Settings.LogFileName = "fletra-" + strings.TrimPrefix(s.cfg.Settings.LogFileName, "myssh-")
		changed = true
	}
	if s.cfg.Settings.MQTTCommandTimeoutSec <= 0 {
		s.cfg.Settings.MQTTCommandTimeoutSec = def.MQTTCommandTimeoutSec
		changed = true
	}
	if strings.TrimSpace(s.cfg.Settings.MQTTDefaultGroup) == "" {
		s.cfg.Settings.MQTTDefaultGroup = def.MQTTDefaultGroup
		changed = true
	}
	if cleaned := UniqueStrings(s.cfg.Settings.MQTTIgnoredAgents); len(cleaned) != len(s.cfg.Settings.MQTTIgnoredAgents) {
		s.cfg.Settings.MQTTIgnoredAgents = cleaned
		changed = true
	}
	if len(s.cfg.Groups) == 0 {
		seen := map[string]bool{}
		for _, h := range s.cfg.Hosts {
			g := strings.TrimSpace(h.Group)
			if g == "" || seen[g] {
				continue
			}
			seen[g] = true
			s.cfg.Groups = append(s.cfg.Groups, g)
		}
		// The derived list must reach disk too; otherwise every restart
		// rebuilds it in memory and the next unrelated save can persist a
		// different ordering.
		if len(s.cfg.Groups) > 0 {
			changed = true
		}
	}
	oldGroups := s.cfg.Groups
	sort.Strings(s.cfg.Groups)
	s.cfg.Groups = UniqueStrings(s.cfg.Groups)
	if !slices.Equal(oldGroups, s.cfg.Groups) {
		changed = true
	}
	// Drop references to credentials that are no longer present.
	valid := map[string]bool{}
	for _, c := range s.cfg.Credentials {
		valid[c.ID] = true
	}
	if s.cfg.Settings.DefaultCredentialID != "" && !valid[s.cfg.Settings.DefaultCredentialID] {
		s.cfg.Settings.DefaultCredentialID = ""
		changed = true
	}
	for i := range s.cfg.Hosts {
		if s.cfg.Hosts[i].CredentialID != "" && !valid[s.cfg.Hosts[i].CredentialID] {
			s.cfg.Hosts[i].CredentialID = ""
			changed = true
		}
		if !hostproto.IsSSH(s.cfg.Hosts[i].Protocol) && s.cfg.Hosts[i].CredentialID != "" {
			s.cfg.Hosts[i].CredentialID = ""
			changed = true
		}
	}
	hasSSHConfigGroup := false
	for _, g := range s.cfg.Groups {
		if g == "ssh_config" {
			hasSSHConfigGroup = true
			break
		}
	}
	if !hasSSHConfigGroup {
		s.cfg.Groups = append(s.cfg.Groups, "ssh_config")
		sort.Strings(s.cfg.Groups)
		changed = true
	}
	if changed {
		if err := s.save(); err != nil {
			return err
		}
	}
	// Drop secrets whose host or credential no longer exists. Deletion is
	// config-first, vault-second; a crash in between leaves an unreachable
	// secret behind. Errors here must not block startup: the config is valid
	// and the orphan cleanup simply retries on the next launch.
	owners := make(map[string]bool, len(s.cfg.Hosts)+len(s.cfg.Credentials))
	for _, h := range s.cfg.Hosts {
		owners["host/"+h.ID] = true
	}
	for _, c := range s.cfg.Credentials {
		owners["credential/"+c.ID] = true
	}
	_ = s.vault.Prune(func(key string) bool {
		owner, _, ok := strings.Cut(key, "/")
		if !ok || (owner != "host" && owner != "credential") {
			return true
		}
		rest := key[len(owner)+1:]
		id, _, ok := strings.Cut(rest, "/")
		if !ok {
			return true
		}
		return owners[owner+"/"+id]
	})
	return nil
}

// save writes config.json. Callers hold the lock.
func (s *Store) save() error {
	data, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(filepath.Join(s.dir, "config.json"), data, 0o600)
}

// Dir is where the app keeps its data.
func (s *Store) Dir() string { return s.dir }

// Vault returns the encrypted credential store.
func (s *Store) Vault() *Vault { return s.vault }

// Settings returns a copy of the app's settings.
func (s *Store) Settings() model.Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.Settings
}

// SetSettings stores connection, logging and SSH config preferences.
func (s *Store) SetSettings(v model.Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.cfg.Settings
	s.cfg.Settings = v
	if err := s.save(); err != nil {
		s.cfg.Settings = old
		return err
	}
	return nil
}

// HostByAgentID returns the discovered host for one MQTT agent ID.
func (s *Store) HostByAgentID(agentID string) (model.HostConfig, bool) {
	agentID = agentproto.NormalizeAgentID(agentID)
	if agentID == "" {
		return model.HostConfig{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, h := range s.cfg.Hosts {
		if agentproto.NormalizeAgentID(h.AgentID) == agentID {
			return h, true
		}
	}
	return model.HostConfig{}, false
}

// UpdateHostMeta renames a host and moves it between groups without touching
// credentials, protocol-specific fields or the updated timestamp.
func (s *Store) UpdateHostMeta(id, name, group string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.cfg.Hosts {
		if s.cfg.Hosts[i].ID != id {
			continue
		}
		old := s.cfg.Hosts[i]
		if strings.TrimSpace(name) != "" {
			s.cfg.Hosts[i].Name = strings.TrimSpace(name)
		}
		s.cfg.Hosts[i].Group = NormalizeGroupName(group)
		Touch(&s.cfg.Hosts[i])
		if err := s.save(); err != nil {
			s.cfg.Hosts[i] = old
			return err
		}
		return nil
	}
	return fmt.Errorf(i18n.L("主机不存在：%s"), id)
}

// MoveHostsToGroup moves several hosts into one group and saves once, so a
// multi-host drag cannot leave half the selection in the old group if an
// intermediate write fails. Hosts already in the group are skipped.
func (s *Store) MoveHostsToGroup(ids []string, group string) (int, error) {
	group = NormalizeGroupName(group)
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old := append([]model.HostConfig(nil), s.cfg.Hosts...)
	moved := 0
	for i := range s.cfg.Hosts {
		if !wanted[s.cfg.Hosts[i].ID] || s.cfg.Hosts[i].Group == group {
			continue
		}
		s.cfg.Hosts[i].Group = group
		Touch(&s.cfg.Hosts[i])
		moved++
	}
	if moved == 0 {
		return 0, nil
	}
	if err := s.save(); err != nil {
		s.cfg.Hosts = old
		return 0, err
	}
	return moved, nil
}

// Hosts returns a copy of every host.
func (s *Store) Hosts() []model.HostConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.HostConfig, len(s.cfg.Hosts))
	copy(out, s.cfg.Hosts)
	return out
}

// Host returns one host.
func (s *Store) Host(id string) (model.HostConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, h := range s.cfg.Hosts {
		if h.ID == id {
			return h, nil
		}
	}
	if rec, ok := s.temp[id]; ok {
		return rec.host, nil
	}
	return model.HostConfig{}, fmt.Errorf(i18n.L("主机不存在：%s"), id)
}

// SetTempHost keeps a host for a local terminal's ssh command. It is not
// written to config.json and does not appear in Hosts.
func (s *Store) SetTempHost(h model.HostConfig, password string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.temp == nil {
		s.temp = map[string]tempHostRecord{}
	}
	s.temp[h.ID] = tempHostRecord{host: h, password: password}
}

// SetTempPassword records a password for a temporary SSH target, used by the
// SFTP and host-overview connections.
func (s *Store) SetTempPassword(id, password string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.temp[id]
	if !ok {
		return
	}
	rec.password = password
	s.temp[id] = rec
}

// SetTempPassphrase records the passphrase of a temporary target's private
// key, used by SFTP and host-overview connections.
func (s *Store) SetTempPassphrase(id, passphrase string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.temp[id]
	if !ok {
		return
	}
	rec.passphrase = passphrase
	s.temp[id] = rec
}

// TempPassphrase returns the in-memory key passphrase of a temporary target.
func (s *Store) TempPassphrase(id string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.temp[id].passphrase
}

// SetTempControl records the OpenSSH control socket of a temporary target.
func (s *Store) SetTempControl(id, path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.temp[id]
	if !ok {
		return
	}
	rec.control = path
	s.temp[id] = rec
}

// TempControl returns the OpenSSH control socket of a temporary target.
func (s *Store) TempControl(id string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.temp[id].control
}

// RemoveTempHost drops a temporary target and its in-memory secret.
func (s *Store) RemoveTempHost(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.temp, id)
}

// IsTempHost reports whether id belongs to a temporary local SSH target.
func (s *Store) IsTempHost(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.temp[id]
	return ok
}

// TempPassword returns the in-memory password of a temporary target.
func (s *Store) TempPassword(id string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.temp[id].password
}

// HasTempPassword reports whether a temporary target has a password.
func (s *Store) HasTempPassword(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.temp[id].password != ""
}

// UpsertHost inserts or replaces a host.
func (s *Store) UpsertHost(h model.HostConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := append([]model.HostConfig(nil), s.cfg.Hosts...)
	for i := range s.cfg.Hosts {
		if s.cfg.Hosts[i].ID == h.ID {
			s.cfg.Hosts[i] = h
			if err := s.save(); err != nil {
				s.cfg.Hosts = old
				return err
			}
			return nil
		}
	}
	s.cfg.Hosts = append(s.cfg.Hosts, h)
	if err := s.save(); err != nil {
		s.cfg.Hosts = old
		return err
	}
	return nil
}

// DeleteHost removes a host and its secrets.
func (s *Store) DeleteHost(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i, h := range s.cfg.Hosts {
		if h.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf(i18n.L("主机不存在：%s"), id)
	}
	old := append([]model.HostConfig(nil), s.cfg.Hosts...)
	s.cfg.Hosts = append(s.cfg.Hosts[:idx], s.cfg.Hosts[idx+1:]...)
	if err := s.save(); err != nil {
		s.cfg.Hosts = old
		return err
	}
	s.vault.Delete(HostPasswordKey(id))
	s.vault.Delete(HostPassphraseKey(id))
	s.vault.Delete(HostRootPasswordKey(id))
	s.vault.Delete(HostProxyPasswordKey(id))
	return nil
}

// Credentials returns the user-defined credentials in creation order.
func (s *Store) Credentials() []model.CredentialConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]model.CredentialConfig(nil), s.cfg.Credentials...)
}

// Credential returns one credential by ID.
func (s *Store) Credential(id string) (model.CredentialConfig, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, c := range s.cfg.Credentials {
		if c.ID == id {
			return c, true
		}
	}
	return model.CredentialConfig{}, false
}

// UpsertCredential creates or updates a credential record.
func (s *Store) UpsertCredential(c model.CredentialConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := append([]model.CredentialConfig(nil), s.cfg.Credentials...)
	for i := range s.cfg.Credentials {
		if s.cfg.Credentials[i].ID == c.ID {
			s.cfg.Credentials[i] = c
			if err := s.save(); err != nil {
				s.cfg.Credentials = old
				return err
			}
			return nil
		}
	}
	s.cfg.Credentials = append(s.cfg.Credentials, c)
	if err := s.save(); err != nil {
		s.cfg.Credentials = old
		return err
	}
	return nil
}

// DeleteCredential removes a credential, detaches every host that used it,
// and clears the default when it pointed here.
func (s *Store) DeleteCredential(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i, c := range s.cfg.Credentials {
		if c.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf(i18n.L("凭据不存在：%s"), id)
	}
	oldCreds := append([]model.CredentialConfig(nil), s.cfg.Credentials...)
	oldHosts := append([]model.HostConfig(nil), s.cfg.Hosts...)
	oldDefault := s.cfg.Settings.DefaultCredentialID
	s.cfg.Credentials = append(s.cfg.Credentials[:idx], s.cfg.Credentials[idx+1:]...)
	if s.cfg.Settings.DefaultCredentialID == id {
		s.cfg.Settings.DefaultCredentialID = ""
	}
	for i := range s.cfg.Hosts {
		if s.cfg.Hosts[i].CredentialID == id {
			s.cfg.Hosts[i].CredentialID = ""
			s.cfg.Hosts[i].UpdatedAt = time.Now()
		}
	}
	if err := s.save(); err != nil {
		s.cfg.Credentials = oldCreds
		s.cfg.Hosts = oldHosts
		s.cfg.Settings.DefaultCredentialID = oldDefault
		return err
	}
	_ = s.vault.Delete(CredentialPasswordKey(id))
	_ = s.vault.Delete(CredentialPassphraseKey(id))
	return nil
}

// SetDefaultCredential marks one credential as the fallback for hosts that
// do not name their own. An empty ID clears the fallback.
func (s *Store) SetDefaultCredential(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id != "" {
		found := false
		for _, c := range s.cfg.Credentials {
			if c.ID == id {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf(i18n.L("凭据不存在：%s"), id)
		}
	}
	old := s.cfg.Settings.DefaultCredentialID
	s.cfg.Settings.DefaultCredentialID = id
	if err := s.save(); err != nil {
		s.cfg.Settings.DefaultCredentialID = old
		return err
	}
	return nil
}

// Groups returns the managed groups. A group may exist before any host
// belongs to it, so this is separate from the hosts' Group fields.
func (s *Store) Groups() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := append([]string(nil), s.cfg.Groups...)
	return out
}

// Tasks returns saved task bindings in creation order.
func (s *Store) Orchestrations() []model.OrchestrationConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.OrchestrationConfig, 0, len(s.cfg.Flows))
	for _, o := range s.cfg.Flows {
		out = append(out, CloneOrchestration(o))
	}
	return out
}

// UpsertOrchestration inserts or replaces a saved workflow.
func (s *Store) UpsertOrchestration(o model.OrchestrationConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	o = CloneOrchestration(o)
	old := append([]model.OrchestrationConfig(nil), s.cfg.Flows...)
	for i := range s.cfg.Flows {
		if s.cfg.Flows[i].ID == o.ID {
			s.cfg.Flows[i] = o
			if err := s.save(); err != nil {
				s.cfg.Flows = old
				return err
			}
			return nil
		}
	}
	s.cfg.Flows = append(s.cfg.Flows, o)
	if err := s.save(); err != nil {
		s.cfg.Flows = old
		return err
	}
	return nil
}

// DeleteOrchestration removes a saved workflow. Existing result files stay on
// disk.
func (s *Store) DeleteOrchestration(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := append([]model.OrchestrationConfig(nil), s.cfg.Flows...)
	out := make([]model.OrchestrationConfig, 0, len(s.cfg.Flows))
	found := false
	for _, o := range s.cfg.Flows {
		if o.ID == id {
			found = true
			continue
		}
		out = append(out, o)
	}
	if !found {
		return fmt.Errorf(i18n.L("编排不存在：%s"), id)
	}
	s.cfg.Flows = out
	if err := s.save(); err != nil {
		s.cfg.Flows = old
		return err
	}
	return nil
}

// Tasks returns saved task bindings in creation order.
func (s *Store) Tasks() []model.TaskConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.TaskConfig, 0, len(s.cfg.Tasks))
	for _, t := range s.cfg.Tasks {
		out = append(out, CloneTask(t))
	}
	return out
}

// UpsertTask inserts or replaces a task binding.
func (s *Store) UpsertTask(t model.TaskConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t = CloneTask(t)
	old := append([]model.TaskConfig(nil), s.cfg.Tasks...)
	for i := range s.cfg.Tasks {
		if s.cfg.Tasks[i].ID == t.ID {
			s.cfg.Tasks[i] = t
			if err := s.save(); err != nil {
				s.cfg.Tasks = old
				return err
			}
			return nil
		}
	}
	s.cfg.Tasks = append(s.cfg.Tasks, t)
	if err := s.save(); err != nil {
		s.cfg.Tasks = old
		return err
	}
	return nil
}

// DeleteTask removes one task. Downloaded result files stay on disk.
func (s *Store) DeleteTask(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := append([]model.TaskConfig(nil), s.cfg.Tasks...)
	out := make([]model.TaskConfig, 0, len(s.cfg.Tasks))
	found := false
	for _, t := range s.cfg.Tasks {
		if t.ID == id {
			found = true
			continue
		}
		out = append(out, t)
	}
	if !found {
		return fmt.Errorf(i18n.L("任务不存在：%s"), id)
	}
	s.cfg.Tasks = out
	if err := s.save(); err != nil {
		s.cfg.Tasks = old
		return err
	}
	return nil
}

func CloneTask(t model.TaskConfig) model.TaskConfig {
	t.Groups = append([]string(nil), t.Groups...)
	t.HostIDs = append([]string(nil), t.HostIDs...)
	t.ExcludeHostIDs = append([]string(nil), t.ExcludeHostIDs...)
	return t
}

func CloneOrchestration(o model.OrchestrationConfig) model.OrchestrationConfig {
	o.InputFiles = append([]string(nil), o.InputFiles...)
	o.ArtifactPaths = append([]string(nil), o.ArtifactPaths...)
	return o
}

func NormalizeGroupName(name string) string {
	name = strings.TrimSpace(name)
	if name == "未分组" {
		return ""
	}
	return name
}

func GroupDisplayName(name string) string {
	if strings.TrimSpace(name) == "" {
		return i18n.L("未分组")
	}
	return name
}

func (s *Store) AddGroup(name string) error {
	name = NormalizeGroupName(name)
	if name == "" {
		return errors.New(i18n.L("「未分组」是默认分组，不需要创建"))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, g := range s.cfg.Groups {
		if g == name {
			return nil
		}
	}
	old := append([]string(nil), s.cfg.Groups...)
	s.cfg.Groups = append(s.cfg.Groups, name)
	if err := s.save(); err != nil {
		s.cfg.Groups = old
		return err
	}
	return nil
}

// RemoveGroup deletes a managed group. Hosts in it are moved to the
// virtual 未分组 group instead of being deleted.
func (s *Store) RemoveGroup(name string) error {
	name = NormalizeGroupName(name)
	if name == "" {
		return errors.New(i18n.L("「未分组」是默认分组，不能删除"))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	oldGroups := append([]string(nil), s.cfg.Groups...)
	oldSettings := s.cfg.Settings
	oldHosts := append([]model.HostConfig(nil), s.cfg.Hosts...)
	out := make([]string, 0, len(s.cfg.Groups))
	for _, g := range s.cfg.Groups {
		if g != name {
			out = append(out, g)
		}
	}
	s.cfg.Groups = out
	if s.cfg.Settings.SSHConfigGroup == name {
		s.cfg.Settings.SSHConfigGroup = ""
	}
	for i := range s.cfg.Hosts {
		if s.cfg.Hosts[i].Group == name {
			s.cfg.Hosts[i].Group = ""
			s.cfg.Hosts[i].UpdatedAt = time.Now()
		}
	}
	if err := s.save(); err != nil {
		s.cfg.Groups = oldGroups
		s.cfg.Settings = oldSettings
		s.cfg.Hosts = oldHosts
		return err
	}
	return nil
}

// RenameGroup renames a managed group and moves its hosts and SSH sync
// settings with it.
func (s *Store) RenameGroup(oldName, newName string) error {
	oldName = NormalizeGroupName(oldName)
	newName = NormalizeGroupName(newName)
	if oldName == "" {
		return errors.New(i18n.L("「未分组」是默认分组，不能重命名"))
	}
	if newName == "" {
		return errors.New(i18n.L("分组名称不能为空"))
	}
	if oldName == newName {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	exists := false
	for _, g := range s.cfg.Groups {
		if g == newName {
			exists = true
			break
		}
	}
	if exists {
		return fmt.Errorf(i18n.L("分组「%s」已存在"), newName)
	}
	oldGroups := append([]string(nil), s.cfg.Groups...)
	oldSettings := s.cfg.Settings
	oldHosts := append([]model.HostConfig(nil), s.cfg.Hosts...)
	replaced := false
	out := make([]string, 0, len(s.cfg.Groups))
	for _, g := range s.cfg.Groups {
		if g == oldName {
			out = append(out, newName)
			replaced = true
			continue
		}
		out = append(out, g)
	}
	if !replaced {
		out = append(out, newName)
	}
	s.cfg.Groups = UniqueStrings(out)
	if s.cfg.Settings.SSHConfigGroup == oldName {
		s.cfg.Settings.SSHConfigGroup = newName
	}
	for i := range s.cfg.Hosts {
		if s.cfg.Hosts[i].Group == oldName {
			s.cfg.Hosts[i].Group = newName
			s.cfg.Hosts[i].UpdatedAt = time.Now()
		}
	}
	if err := s.save(); err != nil {
		s.cfg.Groups = oldGroups
		s.cfg.Settings = oldSettings
		s.cfg.Hosts = oldHosts
		return err
	}
	return nil
}

// KnownHost returns the pinned fingerprint of address, "" when the host was
// never seen.
func (s *Store) KnownHost(address string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.KnownHosts[address]
}

// RememberKnownHost pins the fingerprint of address.
func (s *Store) RememberKnownHost(address, fingerprint string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, had := s.cfg.KnownHosts[address]
	s.cfg.KnownHosts[address] = fingerprint
	if err := s.save(); err != nil {
		if had {
			s.cfg.KnownHosts[address] = old
		} else {
			delete(s.cfg.KnownHosts, address)
		}
		return err
	}
	return nil
}

// ForgetKnownHost removes a pinned fingerprint, so the next connection
// trusts whatever key the server presents.
func (s *Store) ForgetKnownHost(address string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, had := s.cfg.KnownHosts[address]
	delete(s.cfg.KnownHosts, address)
	if err := s.save(); err != nil {
		if had {
			s.cfg.KnownHosts[address] = old
		}
		return err
	}
	return nil
}

// Vault keeps secrets encrypted at rest: AES-256-GCM with a random key kept
// next to the vault in a 0600 file, so neither the vault nor config.json
// reveals passwords on their own.
type Vault struct {
	path    string
	keyPath string
	mu      sync.Mutex
	aead    cipher.AEAD
	items   map[string]string
}

func openVault(path, keyPath string) (*Vault, error) {
	if _, err := os.Stat(path); err == nil {
		if _, keyErr := os.Stat(keyPath); errors.Is(keyErr, os.ErrNotExist) {
			// The vault is still there but its key is gone. Generating a new
			// key here would silently replace the only chance of restoring
			// the old key from a backup, and every existing secret would
			// become undecryptable. Refuse and let the user restore the key.
			return nil, fmt.Errorf(i18n.L("凭据密钥 %s 丢失，无法打开已有凭据库"), keyPath)
		}
	}
	key, err := loadOrCreateKey(keyPath)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	v := &Vault{path: path, keyPath: keyPath, aead: aead, items: map[string]string{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return v, nil
	}
	if err != nil {
		return nil, fmt.Errorf(i18n.L("读取凭据库失败：%w"), err)
	}
	if len(data) < aead.NonceSize() {
		return nil, fmt.Errorf(i18n.L("凭据库 %s 已损坏"), path)
	}
	nonce, ciphertext := data[:aead.NonceSize()], data[aead.NonceSize():]
	plain, err := aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf(i18n.L("无法解密凭据库（vault.key 可能已更换）：%w"), err)
	}
	if err := json.Unmarshal(plain, &v.items); err != nil {
		return nil, fmt.Errorf(i18n.L("凭据库格式错误：%w"), err)
	}
	if v.items == nil {
		v.items = map[string]string{}
	}
	return v, nil
}

func loadOrCreateKey(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		if len(data) != 32 {
			// Never overwrite an existing key just because its length is
			// wrong. Doing so makes every existing vault entry permanently
			// undecryptable and looks like data loss to the user.
			return nil, fmt.Errorf(i18n.L("凭据密钥 %s 长度无效"), path)
		}
		// Repair a key file copied from a backup or created by an older
		// version with wider permissions. A readable vault.key defeats the
		// at-rest encryption, so this must not stay world-readable.
		_ = os.Chmod(path, 0o600)
		return data, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf(i18n.L("读取凭据密钥失败：%w"), err)
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if err := WriteFileAtomic(path, key, 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

// Get returns a secret, "" when there is none.
func (v *Vault) Get(key string) string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.items[key]
}

// Has reports whether a secret is stored.
func (v *Vault) Has(key string) bool { return v.Get(key) != "" }

// Set stores a secret, or deletes it when value is empty.
func (v *Vault) Set(key, value string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	old, hadOld := v.items[key]
	if value == "" {
		delete(v.items, key)
	} else {
		v.items[key] = value
	}
	if err := v.saveLocked(); err != nil {
		// saveLocked writes the whole map. If it fails, the in-memory map
		// must not disagree with the on-disk vault: a later unrelated save
		// would otherwise silently promote a change the caller was told had
		// failed.
		if hadOld {
			v.items[key] = old
		} else {
			delete(v.items, key)
		}
		return err
	}
	return nil
}

// Delete removes a secret.
func (v *Vault) Delete(key string) error {
	return v.Set(key, "")
}

// Prune drops secrets whose owner no longer exists. Host and credential
// removal writes config.json first and clears the vault afterwards; if the
// process stops or the vault write fails between those steps, the secret
// would otherwise stay readable at rest forever with no UI able to show or
// delete it. Running this at load makes the vault self-healing.
func (v *Vault) Prune(keep func(key string) bool) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	removed := map[string]string{}
	for key, value := range v.items {
		if keep(key) {
			continue
		}
		removed[key] = value
		delete(v.items, key)
	}
	if len(removed) == 0 {
		return nil
	}
	if err := v.saveLocked(); err != nil {
		for key, value := range removed {
			v.items[key] = value
		}
		return err
	}
	return nil
}

func (v *Vault) saveLocked() error {
	plain, err := json.Marshal(v.items)
	if err != nil {
		return err
	}
	nonce := make([]byte, v.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	sealed := v.aead.Seal(nonce, nonce, plain, nil)
	return WriteFileAtomic(v.path, sealed, 0o600)
}

func HostPasswordKey(id string) string      { return "host/" + id + "/password" }
func HostProxyPasswordKey(id string) string { return "host/" + id + "/proxy-password" }
func HostPassphraseKey(id string) string    { return "host/" + id + "/passphrase" }
func HostRootPasswordKey(id string) string {
	return "host/" + id + "/root-password"
}

func CredentialPasswordKey(id string) string   { return "credential/" + id + "/password" }
func CredentialPassphraseKey(id string) string { return "credential/" + id + "/passphrase" }

func MQTTPasswordKey() string  { return "mqtt/broker/password" }
func MQTTMasterKeyKey() string { return "mqtt/agent/master-key" }

func WriteFileAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	tmp := path + ".tmp-" + hex.EncodeToString(suffix)
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	closed := false
	defer func() {
		if !closed {
			_ = f.Close()
		}
		if !closed {
			_ = os.Remove(tmp)
		}
	}()
	n, err := f.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	if err != nil {
		return err
	}
	// Rename is atomic, but without fsync the file can be empty or the
	// previous version after a power loss. model.Config, hosts and the vault all
	// land here; durability matters more than the extra sync on save.
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Chmod(mode); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	closed = true
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	// Persist the directory entry too. Some filesystems report EINVAL for
	// directory sync; the data file is already durable, so do not fail the
	// save on that.
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

func ExpandHome(p string) string {
	if p == "" {
		return ""
	}
	if p == "~" {
		home, _ := os.UserHomeDir()
		return home
	}
	if strings.HasPrefix(p, "~/") || (runtime.GOOS == "windows" && strings.HasPrefix(p, `~\`)) {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, p[2:])
	}
	return p
}

func DefaultSettings() model.Settings {
	return model.Settings{
		Language:              i18n.LanguageChinese,
		Theme:                 theme.System,
		Concurrency:           4,
		ConnectTimeoutSec:     15,
		SSHConfigGroup:        "ssh_config",
		LogFileName:           "fletra-${date}.log",
		TaskLogSuccessName:    "task-success-${date}.log",
		TaskLogFailureName:    "task-failure-${date}.log",
		TerminalView:          "tabs",
		AutoCopySelection:     true,
		TerminalFontFamily:    "monospace",
		TerminalFontSize:      13,
		TerminalLineHeight:    1.22,
		TerminalTheme:         "default",
		TerminalCursorStyle:   "block",
		TerminalScrollback:    10000,
		MQTTCommandTimeoutSec: 30,
		MQTTDefaultGroup:      "mqtt_agents",
	}
}

func UniqueStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func NewHostID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "h_" + hex.EncodeToString(b)
}

func NewCommandBlockID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "cmd_" + hex.EncodeToString(b)
}

func NewOrchestrationID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "flow_" + hex.EncodeToString(b)
}

func NewTaskID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "task_" + hex.EncodeToString(b)
}

func NewCredentialID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "cred_" + hex.EncodeToString(b)
}

// Touch keeps UpdatedAt monotonic.
func Touch(h *model.HostConfig) { h.UpdatedAt = time.Now() }
