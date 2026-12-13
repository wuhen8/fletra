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
		// OpenSSH aliases are case-insensitive. Key the map the same way so
		// `Host Web` and a later `Host web` update one record instead of
		// creating a duplicate.
		known[strings.ToLower(strings.TrimSpace(hc.Name))] = hc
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
		existing, found := known[strings.ToLower(name)]
		if found && existing.Source != "ssh-config" {
			result.Skipped++
			continue
		}
		port := item.Port
		if port == 0 {
			port = 22
		}
		proxyJump := strings.TrimSpace(item.ProxyJump)
		loginBlockID := ""
		proxyCommand := strings.TrimSpace(item.ProxyCommand)
		proxyCommandEnabled := false
		proxyCommandImported := true
		if found {
			loginBlockID = existing.LoginBlockID
			// Motty consumes ProxyCommand only the first time a host enters the
			// app. An existing command (including one saved before this marker
			// existed) is a user-visible value; later SSH config edits must not
			// overwrite it or silently re-enable it.
			alreadyImported := existing.ProxyCommandImported || strings.TrimSpace(existing.ProxyCommand) != ""
			if alreadyImported {
				proxyCommand = existing.ProxyCommand
				proxyCommandEnabled = existing.ProxyCommandEnabled
				if strings.TrimSpace(existing.ProxyCommand) != strings.TrimSpace(item.ProxyCommand) {
					result.Warnings = append(result.Warnings, fmt.Sprintf("%s：%s", name, L("SSH 配置中的代理命令已变化；按首次导入规则保留主机中的命令")))
				}
				if proxyCommand != "" && proxyCommandEnabled && proxyJump != "" {
					// The host already owns a proxy command, so a newly added
					// ProxyJump would be rejected by Save as a conflicting route.
					// Keep the command and report the ignored file change instead
					// of dropping the whole host from the sync.
					result.Warnings = append(result.Warnings, fmt.Sprintf("%s：%s", name, L("SSH 配置新增了跳板机；主机保留代理命令，已忽略配置文件中的跳板机")))
					proxyJump = ""
				}
			}
		}
		if proxyCommand != "" && (!found || !existing.ProxyCommandImported) {
			result.Warnings = append(result.Warnings, fmt.Sprintf("%s：%s", name, L("ProxyCommand 只在主机首次导入时带入；默认不执行，需在主机编辑器中确认")))
		}
		in := HostInput{
			Name:                 name,
			Address:              address,
			Port:                 port,
			Username:             strings.TrimSpace(item.User),
			Group:                group,
			AuthMode:             AuthAuto,
			KeyPath:              item.IdentityFile,
			CertificatePath:      item.CertificateFile,
			ProxyJump:            proxyJump,
			ProxyCommand:         proxyCommand,
			ProxyCommandEnabled:  proxyCommandEnabled,
			ProxyCommandImported: proxyCommandImported,
			KeepAliveInterval:    item.KeepAliveInterval,
			KeepAliveCountMax:    item.KeepAliveCountMax,
			KeepAliveDisabled:    item.KeepAliveDisabled,
			LoginBlockID:         loginBlockID,
			Source:               "ssh-config",
		}
		if found {
			in.ID = existing.ID
		}
		out, err := h.Save(in)
		if err != nil {
			result.Skipped++
			result.Warnings = append(result.Warnings, fmt.Sprintf("%s：%v", name, err))
			continue
		}
		if found {
			result.Updated++
		} else {
			result.Added++
		}
		// A later alias in the same config (for example a wildcard block) must
		// see the fields just persisted, including the one-time import marker.
		if saved, err := h.app.Store.Host(out.ID); err == nil {
			known[strings.ToLower(name)] = saved
		}
	}
	return result, nil
}
