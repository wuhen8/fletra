package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/wuhen8/fletra/internal/agentproto"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Store keeps the app's configuration and its encrypted credentials.
type Store struct {
	dir   string
	mu    sync.RWMutex
	cfg   Config
	vault *Vault
	// temp holds hosts that belong to a local terminal's ssh command. They
	// are deliberately outside cfg.Hosts so they never show in the host list
	// or get written to config.json.
	temp map[string]tempHostRecord
}

type tempHostRecord struct {
	host       HostConfig
	password   string
	passphrase string
	control    string
}

// OpenStore loads config.json and the vault from dir, creating both when
// missing.
func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf(L("创建数据目录失败：%w"), err)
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
			s.cfg = Config{Settings: defaultSettings(), KnownHosts: map[string]string{}, Groups: []string{"ssh_config"}}
			return s.save()
		}
		return err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf(L("读取配置失败：%w"), err)
	}
	if cfg.KnownHosts == nil {
		cfg.KnownHosts = map[string]string{}
	}
	s.cfg = cfg
	changed := false
	def := defaultSettings()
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
	if normalizeTerminalSettings(&s.cfg.Settings) {
		changed = true
	}
	if s.cfg.Settings.Language == "" {
		s.cfg.Settings.Language = def.Language
		changed = true
	} else if normalized := normalizeLanguage(s.cfg.Settings.Language); normalized != s.cfg.Settings.Language {
		s.cfg.Settings.Language = normalized
		changed = true
	}
	if normalized := normalizeThemeMode(s.cfg.Settings.Theme); normalized != s.cfg.Settings.Theme {
		s.cfg.Settings.Theme = normalized
		changed = true
	}
	if s.cfg.Settings.SSHConfigGroup == "" {
		s.cfg.Settings.SSHConfigGroup = "ssh_config"
		changed = true
	}
	if migrateLegacyFlowInputs(s.cfg.Flows, s.dir) {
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
	if cleaned := uniqueStrings(s.cfg.Settings.MQTTIgnoredAgents); len(cleaned) != len(s.cfg.Settings.MQTTIgnoredAgents) {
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
	}
	sort.Strings(s.cfg.Groups)
	s.cfg.Groups = uniqueStrings(s.cfg.Groups)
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
		if !isSSHProtocol(s.cfg.Hosts[i].Protocol) && s.cfg.Hosts[i].CredentialID != "" {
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
		return s.save()
	}
	return nil
}

// save writes config.json. Callers hold the lock.
func (s *Store) save() error {
	data, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(s.dir, "config.json"), data, 0o600)
}

// Dir is where the app keeps its data.
func (s *Store) Dir() string { return s.dir }

// Vault returns the encrypted credential store.
func (s *Store) Vault() *Vault { return s.vault }

// Settings returns a copy of the app's settings.
func (s *Store) Settings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.Settings
}

// SetSettings stores connection, logging and SSH config preferences.
func (s *Store) SetSettings(v Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.Settings = v
	return s.save()
}

// HostByAgentID returns the discovered host for one MQTT agent ID.
func (s *Store) HostByAgentID(agentID string) (HostConfig, bool) {
	agentID = agentproto.NormalizeAgentID(agentID)
	if agentID == "" {
		return HostConfig{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, h := range s.cfg.Hosts {
		if agentproto.NormalizeAgentID(h.AgentID) == agentID {
			return h, true
		}
	}
	return HostConfig{}, false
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
		if strings.TrimSpace(name) != "" {
			s.cfg.Hosts[i].Name = strings.TrimSpace(name)
		}
		s.cfg.Hosts[i].Group = normalizeGroupName(group)
		touch(&s.cfg.Hosts[i])
		return s.save()
	}
	return fmt.Errorf(L("主机不存在：%s"), id)
}

// MoveHostsToGroup moves several hosts into one group and saves once, so a
// multi-host drag cannot leave half the selection in the old group if an
// intermediate write fails. Hosts already in the group are skipped.
func (s *Store) MoveHostsToGroup(ids []string, group string) (int, error) {
	group = normalizeGroupName(group)
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	moved := 0
	for i := range s.cfg.Hosts {
		if !wanted[s.cfg.Hosts[i].ID] || s.cfg.Hosts[i].Group == group {
			continue
		}
		s.cfg.Hosts[i].Group = group
		touch(&s.cfg.Hosts[i])
		moved++
	}
	if moved == 0 {
		return 0, nil
	}
	return moved, s.save()
}

// Hosts returns a copy of every host.
func (s *Store) Hosts() []HostConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]HostConfig, len(s.cfg.Hosts))
	copy(out, s.cfg.Hosts)
	return out
}

// Host returns one host.
func (s *Store) Host(id string) (HostConfig, error) {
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
	return HostConfig{}, fmt.Errorf(L("主机不存在：%s"), id)
}

// SetTempHost keeps a host for a local terminal's ssh command. It is not
// written to config.json and does not appear in Hosts.
func (s *Store) SetTempHost(h HostConfig, password string) {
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
func (s *Store) UpsertHost(h HostConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.cfg.Hosts {
		if s.cfg.Hosts[i].ID == h.ID {
			s.cfg.Hosts[i] = h
			return s.save()
		}
	}
	s.cfg.Hosts = append(s.cfg.Hosts, h)
	return s.save()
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
		return fmt.Errorf(L("主机不存在：%s"), id)
	}
	s.cfg.Hosts = append(s.cfg.Hosts[:idx], s.cfg.Hosts[idx+1:]...)
	if err := s.save(); err != nil {
		return err
	}
	s.vault.Delete(hostPasswordKey(id))
	s.vault.Delete(hostPassphraseKey(id))
	s.vault.Delete(hostRootPasswordKey(id))
	return nil
}

// Credentials returns the user-defined credentials in creation order.
func (s *Store) Credentials() []CredentialConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]CredentialConfig(nil), s.cfg.Credentials...)
}

// Credential returns one credential by ID.
func (s *Store) Credential(id string) (CredentialConfig, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, c := range s.cfg.Credentials {
		if c.ID == id {
			return c, true
		}
	}
	return CredentialConfig{}, false
}

// UpsertCredential creates or updates a credential record.
func (s *Store) UpsertCredential(c CredentialConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.cfg.Credentials {
		if s.cfg.Credentials[i].ID == c.ID {
			s.cfg.Credentials[i] = c
			return s.save()
		}
	}
	s.cfg.Credentials = append(s.cfg.Credentials, c)
	return s.save()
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
		return fmt.Errorf(L("凭据不存在：%s"), id)
	}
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
		return err
	}
	_ = s.vault.Delete(credentialPasswordKey(id))
	_ = s.vault.Delete(credentialPassphraseKey(id))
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
			return fmt.Errorf(L("凭据不存在：%s"), id)
		}
	}
	s.cfg.Settings.DefaultCredentialID = id
	return s.save()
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
func (s *Store) Orchestrations() []OrchestrationConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]OrchestrationConfig, 0, len(s.cfg.Flows))
	for _, o := range s.cfg.Flows {
		out = append(out, cloneOrchestration(o))
	}
	return out
}

// UpsertOrchestration inserts or replaces a saved workflow.
func (s *Store) UpsertOrchestration(o OrchestrationConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	o = cloneOrchestration(o)
	for i := range s.cfg.Flows {
		if s.cfg.Flows[i].ID == o.ID {
			s.cfg.Flows[i] = o
			return s.save()
		}
	}
	s.cfg.Flows = append(s.cfg.Flows, o)
	return s.save()
}

// DeleteOrchestration removes a saved workflow. Existing result files stay on
// disk.
func (s *Store) DeleteOrchestration(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.cfg.Flows[:0]
	found := false
	for _, o := range s.cfg.Flows {
		if o.ID == id {
			found = true
			continue
		}
		out = append(out, o)
	}
	if !found {
		return fmt.Errorf(L("编排不存在：%s"), id)
	}
	s.cfg.Flows = out
	return s.save()
}

// Tasks returns saved task bindings in creation order.
func (s *Store) Tasks() []TaskConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]TaskConfig, 0, len(s.cfg.Tasks))
	for _, t := range s.cfg.Tasks {
		out = append(out, cloneTask(t))
	}
	return out
}

// UpsertTask inserts or replaces a task binding.
func (s *Store) UpsertTask(t TaskConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t = cloneTask(t)
	for i := range s.cfg.Tasks {
		if s.cfg.Tasks[i].ID == t.ID {
			s.cfg.Tasks[i] = t
			return s.save()
		}
	}
	s.cfg.Tasks = append(s.cfg.Tasks, t)
	return s.save()
}

// DeleteTask removes one task. Downloaded result files stay on disk.
func (s *Store) DeleteTask(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.cfg.Tasks[:0]
	found := false
	for _, t := range s.cfg.Tasks {
		if t.ID == id {
			found = true
			continue
		}
		out = append(out, t)
	}
	if !found {
		return fmt.Errorf(L("任务不存在：%s"), id)
	}
	s.cfg.Tasks = out
	return s.save()
}

func cloneTask(t TaskConfig) TaskConfig {
	t.Groups = append([]string(nil), t.Groups...)
	t.HostIDs = append([]string(nil), t.HostIDs...)
	return t
}

func cloneOrchestration(o OrchestrationConfig) OrchestrationConfig {
	o.InputFiles = append([]string(nil), o.InputFiles...)
	o.ArtifactPaths = append([]string(nil), o.ArtifactPaths...)
	return o
}

func normalizeGroupName(name string) string {
	name = strings.TrimSpace(name)
	if name == "未分组" {
		return ""
	}
	return name
}

func groupDisplayName(name string) string {
	if strings.TrimSpace(name) == "" {
		return L("未分组")
	}
	return name
}

func (s *Store) AddGroup(name string) error {
	name = normalizeGroupName(name)
	if name == "" {
		return errors.New(L("「未分组」是默认分组，不需要创建"))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, g := range s.cfg.Groups {
		if g == name {
			return nil
		}
	}
	s.cfg.Groups = append(s.cfg.Groups, name)
	return s.save()
}

// RemoveGroup deletes a managed group. Hosts in it are moved to the
// virtual 未分组 group instead of being deleted.
func (s *Store) RemoveGroup(name string) error {
	name = normalizeGroupName(name)
	if name == "" {
		return errors.New(L("「未分组」是默认分组，不能删除"))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.cfg.Groups[:0]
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
	return s.save()
}

// RenameGroup renames a managed group and moves its hosts and SSH sync
// settings with it.
func (s *Store) RenameGroup(oldName, newName string) error {
	oldName = normalizeGroupName(oldName)
	newName = normalizeGroupName(newName)
	if oldName == "" {
		return errors.New(L("「未分组」是默认分组，不能重命名"))
	}
	if newName == "" {
		return errors.New(L("分组名称不能为空"))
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
		return fmt.Errorf(L("分组「%s」已存在"), newName)
	}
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
	s.cfg.Groups = uniqueStrings(out)
	if s.cfg.Settings.SSHConfigGroup == oldName {
		s.cfg.Settings.SSHConfigGroup = newName
	}
	for i := range s.cfg.Hosts {
		if s.cfg.Hosts[i].Group == oldName {
			s.cfg.Hosts[i].Group = newName
			s.cfg.Hosts[i].UpdatedAt = time.Now()
		}
	}
	return s.save()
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
	s.cfg.KnownHosts[address] = fingerprint
	return s.save()
}

// ForgetKnownHost removes a pinned fingerprint, so the next connection
// trusts whatever key the server presents.
func (s *Store) ForgetKnownHost(address string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.cfg.KnownHosts, address)
	return s.save()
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
		return nil, fmt.Errorf(L("读取凭据库失败：%w"), err)
	}
	if len(data) < aead.NonceSize() {
		return nil, fmt.Errorf(L("凭据库 %s 已损坏"), path)
	}
	nonce, ciphertext := data[:aead.NonceSize()], data[aead.NonceSize():]
	plain, err := aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf(L("无法解密凭据库（vault.key 可能已更换）：%w"), err)
	}
	if err := json.Unmarshal(plain, &v.items); err != nil {
		return nil, fmt.Errorf(L("凭据库格式错误：%w"), err)
	}
	if v.items == nil {
		v.items = map[string]string{}
	}
	return v, nil
}

func loadOrCreateKey(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err == nil && len(data) == 32 {
		return data, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf(L("读取凭据密钥失败：%w"), err)
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if err := writeFileAtomic(path, key, 0o600); err != nil {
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
	if value == "" {
		delete(v.items, key)
	} else {
		v.items[key] = value
	}
	return v.saveLocked()
}

// Delete removes a secret.
func (v *Vault) Delete(key string) error {
	return v.Set(key, "")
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
	return writeFileAtomic(v.path, sealed, 0o600)
}

func hostPasswordKey(id string) string   { return "host/" + id + "/password" }
func hostPassphraseKey(id string) string { return "host/" + id + "/passphrase" }
func hostRootPasswordKey(id string) string {
	return "host/" + id + "/root-password"
}

func credentialPasswordKey(id string) string   { return "credential/" + id + "/password" }
func credentialPassphraseKey(id string) string { return "credential/" + id + "/passphrase" }

func mqttPasswordKey() string  { return "mqtt/broker/password" }
func mqttMasterKeyKey() string { return "mqtt/agent/master-key" }

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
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
	// previous version after a power loss. Config, hosts and the vault all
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

func expandHome(p string) string {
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

func defaultSettings() Settings {
	return Settings{
		Language:              LanguageChinese,
		Theme:                 appThemeSystem,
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

func uniqueStrings(in []string) []string {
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

func newHostID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "h_" + hex.EncodeToString(b)
}

func newCommandBlockID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "cmd_" + hex.EncodeToString(b)
}

func newOrchestrationID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "flow_" + hex.EncodeToString(b)
}

func newTaskID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "task_" + hex.EncodeToString(b)
}

func newCredentialID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "cred_" + hex.EncodeToString(b)
}

// touch keeps UpdatedAt monotonic.
func touch(h *HostConfig) { h.UpdatedAt = time.Now() }
