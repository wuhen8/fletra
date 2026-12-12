package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wuhen8/fletra/internal/sshconfig"
)

func localSSHUser() string {
	return sshconfig.LocalSSHUser()
}

func defaultSSHConfigPath() string {
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".ssh", "config")
	}
	return "~/.ssh/config"
}

// SSHConfigSyncResult describes what one sync pass changed.
type SSHConfigSyncResult struct {
	Path     string
	Group    string
	Added    int
	Updated  int
	Skipped  int
	Warnings []string
}

func (r SSHConfigSyncResult) Summary() string {
	return fmt.Sprintf(L("SSH 配置同步完成：新增 %d 台，更新 %d 台，跳过 %d 台"), r.Added, r.Updated, r.Skipped)
}

// SyncSSHConfig imports concrete hosts from an OpenSSH config into one group.
// Only hosts that were themselves created by a previous sync are updated;
// manually created hosts with the same name are never overwritten, and hosts
// removed from the file are left in place so local edits are not lost.
func (h *Hosts) SyncSSHConfig(path, group string) (SSHConfigSyncResult, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return SSHConfigSyncResult{}, fmt.Errorf("%s", L("请先指定 SSH 配置文件路径"))
	}
	group = normalizeGroupName(group)
	if group != "" {
		if err := h.app.Store.AddGroup(group); err != nil {
			return SSHConfigSyncResult{}, err
		}
	}
	imported, err := sshconfig.ParseSSHConfig(path)
	if err != nil {
		return SSHConfigSyncResult{}, err
	}
	result := SSHConfigSyncResult{Path: path, Group: group, Warnings: append([]string{}, imported.Warnings...)}
	known := map[string]HostConfig{}
	for _, hc := range h.app.Store.Hosts() {
		known[hc.Name] = hc
	}
	for _, item := range imported.Hosts {
		name := strings.TrimSpace(item.Alias)
		if name == "" {
			result.Skipped++
			continue
		}
		address := strings.TrimSpace(item.HostName)
		if address == "" {
			address = name
		}
		existing, found := known[name]
		if found && existing.Source != "ssh-config" {
			result.Skipped++
			continue
		}
		port := item.Port
		if port == 0 {
			port = 22
		}
		loginBlockID := ""
		proxyCommandEnabled := false
		if found {
			loginBlockID = existing.LoginBlockID
			// Re-syncing the same imported command must not silently disable a
			// command the user has already confirmed. A changed command starts
			// unconfirmed again.
			if existing.ProxyCommandEnabled &&
				strings.TrimSpace(existing.ProxyCommand) == strings.TrimSpace(item.ProxyCommand) {
				proxyCommandEnabled = true
			}
		}
		in := HostInput{
			Name:                name,
			Address:             address,
			Port:                port,
			Username:            strings.TrimSpace(item.User),
			Group:               group,
			AuthMode:            AuthAuto,
			KeyPath:             item.IdentityFile,
			CertificatePath:     item.CertificateFile,
			ProxyJump:           item.ProxyJump,
			ProxyCommand:        item.ProxyCommand,
			ProxyCommandEnabled: proxyCommandEnabled,
			KeepAliveInterval:   item.KeepAliveInterval,
			KeepAliveCountMax:   item.KeepAliveCountMax,
			KeepAliveDisabled:   item.KeepAliveDisabled,
			LoginBlockID:        loginBlockID,
			Source:              "ssh-config",
		}
		if found {
			in.ID = existing.ID
		}
		if _, err := h.Save(in); err != nil {
			result.Skipped++
			result.Warnings = append(result.Warnings, fmt.Sprintf("%s：%v", name, err))
			continue
		}
		if found {
			result.Updated++
		} else {
			result.Added++
			known[name] = HostConfig{Name: name, Source: "ssh-config", Group: group}
		}
	}
	return result, nil
}
