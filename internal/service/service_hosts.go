package service

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/wuhen8/fletra/internal/hostproto"
)

// Hosts is the service the page calls to manage hosts and credentials.
type Hosts struct {
	app *App
}

// List returns every host, in the order they were added.
func (h *Hosts) List() []HostSummary {
	hosts := h.app.Store.Hosts()
	out := make([]HostSummary, 0, len(hosts))
	for _, hc := range hosts {
		out = append(out, h.app.Summary(hc))
	}
	return out
}

// Get returns one host.
func (h *Hosts) Get(id string) (HostSummary, error) {
	hc, err := h.app.Store.Host(id)
	if err != nil {
		return HostSummary{}, err
	}
	return h.app.Summary(hc), nil
}

// Save creates or updates a host and returns it. A password or passphrase is
// only written when the input marks it changed.
func (h *Hosts) Save(in HostInput) (HostSummary, error) {
	protocol := hostproto.NormalizeProtocol(in.Protocol)
	if protocol == ProtocolAgent {
		if strings.TrimSpace(in.ID) == "" {
			return HostSummary{}, errors.New(L("Agent 由 MQTT 自动发现，不能手动新建"))
		}
		name := strings.TrimSpace(in.Name)
		if name == "" {
			return HostSummary{}, errors.New(L("请填写名称"))
		}
		group := normalizeGroupName(in.Group)
		if group != "" {
			if err := h.app.Store.AddGroup(group); err != nil {
				return HostSummary{}, err
			}
		}
		if err := h.app.Store.UpdateHostMeta(in.ID, name, group); err != nil {
			return HostSummary{}, err
		}
		hc, err := h.app.Store.Host(in.ID)
		if err != nil {
			return HostSummary{}, err
		}
		return h.app.Summary(hc), nil
	}
	address := strings.TrimSpace(in.Address)
	username := strings.TrimSpace(in.Username)
	if strings.HasPrefix(username, "-") || strings.ContainsAny(username, "@ \t\r\n\x00") {
		return HostSummary{}, errors.New(L("用户名包含非法字符"))
	}
	serialDevice := strings.TrimSpace(in.SerialPort)
	port := in.Port
	if protocol == ProtocolSerial {
		if serialDevice == "" {
			return HostSummary{}, errors.New(L("请填写串口设备"))
		}
		port = 0
	} else {
		if address == "" {
			return HostSummary{}, errors.New(L("请填写主机地址"))
		}
		// These values become a command-line target for the system ssh
		// helper used by local SFTP, and an @ in an address would silently
		// change the user part. Reject them at the model boundary.
		if strings.HasPrefix(address, "-") || strings.ContainsAny(address, " \t\r\n\x00@") {
			return HostSummary{}, errors.New(L("主机地址包含非法字符"))
		}
		// The port has its own field. A colon in a non-IPv6 address is
		// usually a pasted host:port pair and would be passed to ssh as one
		// opaque target; reject it instead of guessing.
		if strings.Contains(address, ":") {
			ip, err := netip.ParseAddr(strings.Trim(address, "[]"))
			if err != nil || !ip.Is6() {
				return HostSummary{}, errors.New(L("主机地址包含非法字符"))
			}
		}
		if port == 0 {
			port = hostproto.DefaultPort(protocol)
		}
		if port < 1 || port > 65535 {
			return HostSummary{}, errors.New(L("端口需在 1 到 65535 之间"))
		}
	}
	mode := in.AuthMode
	if mode == "" {
		mode = AuthAuto
	}
	if mode != AuthAuto && mode != AuthPassword && mode != AuthKey {
		return HostSummary{}, fmt.Errorf(L("未知的认证方式：%s"), mode)
	}
	id := in.ID
	var existing *HostConfig
	if id != "" {
		hc, err := h.app.Store.Host(id)
		if err == nil {
			existing = &hc
		}
	}
	if existing == nil {
		id = newHostID()
	}
	created := time.Now()
	if existing != nil {
		created = existing.CreatedAt
	}
	source := strings.TrimSpace(in.Source)
	if source == "" && existing != nil {
		source = existing.Source
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = serialDevice
		if protocol != ProtocolSerial {
			name = address
		}
	}
	keyPath := expandHome(strings.TrimSpace(in.KeyPath))
	credentialID := strings.TrimSpace(in.CredentialID)
	if credentialID != "" {
		if protocol != ProtocolSSH {
			credentialID = ""
		} else if _, ok := h.app.Store.Credential(credentialID); !ok {
			return HostSummary{}, errors.New(L("选择的凭据不存在，请重新选择"))
		}
	}
	autoTrustHostKey := false
	if existing != nil {
		autoTrustHostKey = existing.AutoTrustHostKey
	}
	if in.AutoTrustHostKeyChanged {
		autoTrustHostKey = in.AutoTrustHostKey
	}
	loginBlockID := ""
	if protocol == ProtocolSSH {
		loginBlockID = strings.TrimSpace(in.LoginBlockID)
		if loginBlockID != "" {
			found := false
			for _, block := range h.app.Store.Settings().CommandBlocks {
				if block.ID == loginBlockID {
					found = true
					break
				}
			}
			if !found {
				return HostSummary{}, errors.New(L("登录后执行的代码块不存在，请重新选择"))
			}
		}
	}
	proxyJump := strings.TrimSpace(in.ProxyJump)
	if strings.EqualFold(proxyJump, "none") {
		proxyJump = ""
	}
	proxyType := strings.ToLower(strings.TrimSpace(in.ProxyType))
	if proxyType == "none" {
		proxyType = ""
	}
	proxyCommand := strings.TrimSpace(in.ProxyCommand)
	proxyCommandEnabled := in.ProxyCommandEnabled && proxyCommand != ""
	proxyCommandImported := in.ProxyCommandImported
	if existing != nil && (existing.ProxyCommandImported || strings.TrimSpace(existing.ProxyCommand) != "") {
		// A command saved before the marker existed is already user-visible
		// state. Treat it as consumed so clearing it does not make the next
		// SSH config sync silently import it again.
		proxyCommandImported = true
	}
	if protocol == ProtocolSSH {
		if len(proxyCommand) > 8192 {
			return HostSummary{}, errors.New(L("代理命令过长（最多 8192 字节）"))
		}
		if strings.ContainsAny(proxyCommand, "\r\n") {
			return HostSummary{}, errors.New(L("代理命令不能包含换行"))
		}
		if proxyCommandEnabled && (proxyJump != "" || proxyType != "") {
			return HostSummary{}, errors.New(L("启用的代理命令不能与跳板机或 SOCKS/HTTP 代理同时使用"))
		}
	} else {
		proxyJump = ""
		proxyCommand = ""
		proxyCommandEnabled = false
	}
	proxyAddress := strings.TrimSpace(in.ProxyAddress)
	proxyPort := in.ProxyPort
	proxyUsername := strings.TrimSpace(in.ProxyUsername)
	if protocol == ProtocolSSH && proxyType != "" {
		if proxyType != "socks5" && proxyType != "http" {
			return HostSummary{}, errors.New(L("代理类型仅支持 SOCKS5 或 HTTP"))
		}
		if proxyAddress == "" {
			return HostSummary{}, errors.New(L("请填写代理服务器地址"))
		}
		if proxyPort == 0 {
			if proxyType == "socks5" {
				proxyPort = 1080
			} else {
				proxyPort = 8080
			}
		}
		if proxyPort < 1 || proxyPort > 65535 {
			return HostSummary{}, errors.New(L("代理端口需在 1 到 65535 之间"))
		}
	}
	keepAliveInterval := in.KeepAliveInterval
	if keepAliveInterval <= 0 {
		keepAliveInterval = 30
	}
	if keepAliveInterval > 86400 {
		return HostSummary{}, errors.New(L("保活间隔需在 1 到 86400 秒之间"))
	}
	keepAliveCountMax := in.KeepAliveCountMax
	if keepAliveCountMax <= 0 {
		keepAliveCountMax = 3
	}
	if keepAliveCountMax > 100 {
		return HostSummary{}, errors.New(L("保活失败次数需在 1 到 100 之间"))
	}
	hc := HostConfig{
		ID:                   id,
		Name:                 name,
		Protocol:             protocol,
		Address:              address,
		Port:                 port,
		SerialPort:           serialDevice,
		Username:             username,
		CredentialID:         credentialID,
		Group:                normalizeGroupName(in.Group),
		AuthMode:             mode,
		KeyPath:              keyPath,
		CertificatePath:      expandHome(strings.TrimSpace(in.CertificatePath)),
		ProxyJump:            proxyJump,
		ProxyCommand:         proxyCommand,
		ProxyCommandEnabled:  proxyCommandEnabled,
		ProxyCommandImported: proxyCommandImported,
		ProxyType:            proxyType,
		ProxyAddress:         proxyAddress,
		ProxyPort:            proxyPort,
		ProxyUsername:        proxyUsername,
		FTPS:                 in.FTPS,
		KeepAliveInterval:    keepAliveInterval,
		KeepAliveCountMax:    keepAliveCountMax,
		KeepAliveDisabled:    in.KeepAliveDisabled,
		LoginBlockID:         loginBlockID,
		AutoTrustHostKey:     autoTrustHostKey,
		Source:               source,
		CreatedAt:            created,
	}
	if protocol == ProtocolSerial {
		baud := in.SerialBaud
		if baud == 0 {
			baud = 115200
		}
		bits := in.SerialDataBits
		if bits == 0 {
			bits = 8
		}
		stop := in.SerialStopBits
		if stop == 0 {
			stop = 1
		}
		parity := strings.ToLower(strings.TrimSpace(in.SerialParity))
		if parity == "" {
			parity = SerialParityNone
		}
		flow := strings.ToLower(strings.TrimSpace(in.SerialFlow))
		if flow == "" {
			flow = SerialFlowNone
		}
		if !hostproto.ValidSerialBaud(baud) {
			return HostSummary{}, errors.New(L("不支持的串口波特率"))
		}
		if !hostproto.ValidSerialDataBits(bits) || !hostproto.ValidSerialStopBits(stop) {
			return HostSummary{}, errors.New(L("串口数据位需为 5–8，停止位需为 1 或 2"))
		}
		if !hostproto.ValidSerialParity(parity) {
			return HostSummary{}, errors.New(L("未知的串口校验方式"))
		}
		if !hostproto.ValidSerialFlow(flow) {
			return HostSummary{}, errors.New(L("未知的串口流控方式"))
		}
		hc.SerialBaud = baud
		hc.SerialDataBits = bits
		hc.SerialStopBits = stop
		hc.SerialParity = parity
		hc.SerialFlow = flow
	}
	if protocol != ProtocolSSH {
		// SSH-only identity, key and proxy fields do not apply to other
		// protocols. FTP keeps its own username/password; Telnet and serial
		// authenticate or carry data inside the terminal instead.
		if protocol != ProtocolFTP {
			hc.Username = ""
		}
		hc.CredentialID = ""
		hc.AuthMode = AuthAuto
		hc.KeyPath = ""
		hc.CertificatePath = ""
		hc.ProxyJump = ""
		hc.ProxyCommand = ""
		hc.ProxyCommandEnabled = false
		hc.ProxyCommandImported = false
		hc.ProxyType = ""
		hc.ProxyAddress = ""
		hc.ProxyPort = 0
		hc.ProxyUsername = ""
		if protocol != ProtocolFTP {
			// FTPS is an FTP transport flag. Saving an FTP host must not
			// silently turn explicit TLS off just because the protocol is
			// not SSH.
			hc.FTPS = false
		}
		hc.LoginBlockID = ""
		hc.KeepAliveInterval = 0
		hc.KeepAliveCountMax = 0
		hc.KeepAliveDisabled = false
		hc.AutoTrustHostKey = false
	}
	touch(&hc)
	vault := h.app.Store.Vault()
	secretKeys := []string{
		hostPasswordKey(id),
		hostPassphraseKey(id),
		hostRootPasswordKey(id),
		hostProxyPasswordKey(id),
	}
	oldSecrets := make(map[string]string, len(secretKeys))
	for _, key := range secretKeys {
		oldSecrets[key] = vault.Get(key)
	}
	if err := h.app.Store.UpsertHost(hc); err != nil {
		return HostSummary{}, err
	}
	// Config and vault are separate files, so a vault failure after the host
	// record was written must put the host and every touched secret back.
	// Otherwise the page reports a failed save while config.json already
	// names a password that was never persisted.
	rollback := func(cause error) (HostSummary, error) {
		if existing != nil {
			_ = h.app.Store.UpsertHost(*existing)
		} else {
			_ = h.app.Store.DeleteHost(id)
		}
		for key, value := range oldSecrets {
			_ = vault.Set(key, value)
		}
		return HostSummary{}, cause
	}
	if existing != nil && hostproto.NormalizeProtocol(existing.Protocol) != protocol {
		// A password saved for SSH is not an FTP password. Changing the
		// protocol starts with a clean secret store unless the form supplies
		// a new password below.
		for _, key := range secretKeys {
			if err := vault.Delete(key); err != nil {
				return rollback(err)
			}
		}
	}
	if in.PasswordChanged && (protocol == ProtocolSSH || protocol == ProtocolFTP) {
		if err := vault.Set(hostPasswordKey(id), in.Password); err != nil {
			return rollback(err)
		}
	}
	if in.KeyPassphraseChanged && protocol == ProtocolSSH {
		if err := vault.Set(hostPassphraseKey(id), in.KeyPassphrase); err != nil {
			return rollback(err)
		}
	}
	if in.RootPasswordChanged && protocol == ProtocolSSH {
		if err := vault.Set(hostRootPasswordKey(id), in.RootPassword); err != nil {
			return rollback(err)
		}
	}
	if protocol == ProtocolSSH && hc.ProxyType != "" {
		if in.ProxyPasswordChanged {
			if err := vault.Set(hostProxyPasswordKey(id), in.ProxyPassword); err != nil {
				return rollback(err)
			}
		}
	} else {
		if err := vault.Delete(hostProxyPasswordKey(id)); err != nil {
			return rollback(err)
		}
	}
	if hc.Group != "" {
		if err := h.app.Store.AddGroup(hc.Group); err != nil {
			return rollback(err)
		}
	}
	// Credentials, protocol or the address may have changed: start over.
	h.app.Hub.Disconnect(id)
	return h.app.Summary(hc), nil
}

// SetPassword stores a host password without touching any other setting.
// It is used after an interactive password prompt succeeds.
func (h *Hosts) SetPassword(id, password string) error {
	if _, err := h.app.Store.Host(id); err != nil {
		return err
	}
	return h.app.Store.Vault().Set(hostPasswordKey(id), password)
}

// Remove deletes a host and its saved credentials.
func (h *Hosts) Remove(id string) error {
	if hc, err := h.app.Store.Host(id); err == nil && hostproto.IsAgent(hc.Protocol) {
		if err := h.app.Agents.IgnoreAgent(hc.AgentID); err != nil {
			return err
		}
	}
	h.app.Hub.Disconnect(id)
	return h.app.Store.DeleteHost(id)
}

// ChooseKey shows the system's open dialog for a private key.
func (h *Hosts) ChooseKey(ctx context.Context) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: mygo.CallerWindow(ctx),
		Title:  L("选择私钥文件"),
		Filters: []mygo.FileFilter{
			{Name: L("私钥"), Extensions: []string{"pem", "key", "ppk", "*"}},
		},
		ShowHiddenFiles: true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// Trust forgets a host's pinned key, so the next login accepts the key the
// server presents.
func (h *Hosts) Trust(id string) error {
	return h.app.Hub.TrustHost(id)
}

// summary builds the safe view of a host.
