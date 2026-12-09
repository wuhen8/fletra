package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/wuhen8/fletra/internal/auth"
	"github.com/wuhen8/fletra/internal/hostproto"
)

// Hosts is the service the page calls to manage hosts and credentials.
type Hosts struct {
	app *App
}

// List returns every host, in the order they were added.
func (h *Hosts) List() []HostSummary {
	hosts := h.app.store.Hosts()
	out := make([]HostSummary, 0, len(hosts))
	for _, hc := range hosts {
		out = append(out, h.app.summary(hc))
	}
	return out
}

// Get returns one host.
func (h *Hosts) Get(id string) (HostSummary, error) {
	hc, err := h.app.store.Host(id)
	if err != nil {
		return HostSummary{}, err
	}
	return h.app.summary(hc), nil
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
			if err := h.app.store.AddGroup(group); err != nil {
				return HostSummary{}, err
			}
		}
		if err := h.app.store.UpdateHostMeta(in.ID, name, group); err != nil {
			return HostSummary{}, err
		}
		hc, err := h.app.store.Host(in.ID)
		if err != nil {
			return HostSummary{}, err
		}
		return h.app.summary(hc), nil
	}
	address := strings.TrimSpace(in.Address)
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
		hc, err := h.app.store.Host(id)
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
		} else if _, ok := h.app.store.Credential(credentialID); !ok {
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
			for _, block := range h.app.store.Settings().CommandBlocks {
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
		ID:                id,
		Name:              name,
		Protocol:          protocol,
		Address:           address,
		Port:              port,
		SerialPort:        serialDevice,
		Username:          strings.TrimSpace(in.Username),
		CredentialID:      credentialID,
		Group:             strings.TrimSpace(in.Group),
		AuthMode:          mode,
		KeyPath:           keyPath,
		CertificatePath:   expandHome(strings.TrimSpace(in.CertificatePath)),
		ProxyJump:         strings.TrimSpace(in.ProxyJump),
		FTPS:              in.FTPS,
		KeepAliveInterval: keepAliveInterval,
		KeepAliveCountMax: keepAliveCountMax,
		KeepAliveDisabled: in.KeepAliveDisabled,
		LoginBlockID:      loginBlockID,
		AutoTrustHostKey:  autoTrustHostKey,
		Source:            source,
		CreatedAt:         created,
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
		hc.FTPS = false
		hc.LoginBlockID = ""
		hc.KeepAliveInterval = 0
		hc.KeepAliveCountMax = 0
		hc.KeepAliveDisabled = false
		hc.AutoTrustHostKey = false
	}
	touch(&hc)
	if err := h.app.store.UpsertHost(hc); err != nil {
		return HostSummary{}, err
	}
	vault := h.app.store.Vault()
	if existing != nil && hostproto.NormalizeProtocol(existing.Protocol) != protocol {
		// A password saved for SSH is not an FTP password. Changing the
		// protocol starts with a clean secret store unless the form supplies
		// a new password below.
		_ = vault.Delete(hostPasswordKey(id))
		_ = vault.Delete(hostPassphraseKey(id))
		_ = vault.Delete(hostRootPasswordKey(id))
	}
	if in.PasswordChanged && (protocol == ProtocolSSH || protocol == ProtocolFTP) {
		if err := vault.Set(hostPasswordKey(id), in.Password); err != nil {
			return HostSummary{}, err
		}
	}
	if in.KeyPassphraseChanged && protocol == ProtocolSSH {
		if err := vault.Set(hostPassphraseKey(id), in.KeyPassphrase); err != nil {
			return HostSummary{}, err
		}
	}
	if in.RootPasswordChanged && protocol == ProtocolSSH {
		if err := vault.Set(hostRootPasswordKey(id), in.RootPassword); err != nil {
			return HostSummary{}, err
		}
	}
	if hc.Group != "" {
		_ = h.app.store.AddGroup(hc.Group)
	}
	// Credentials, protocol or the address may have changed: start over.
	h.app.hub.Disconnect(id)
	return h.app.summary(hc), nil
}

// SetPassword stores a host password without touching any other setting.
// It is used after an interactive password prompt succeeds.
func (h *Hosts) SetPassword(id, password string) error {
	if _, err := h.app.store.Host(id); err != nil {
		return err
	}
	return h.app.store.Vault().Set(hostPasswordKey(id), password)
}

// Remove deletes a host and its saved credentials.
func (h *Hosts) Remove(id string) error {
	if hc, err := h.app.store.Host(id); err == nil && hostproto.IsAgent(hc.Protocol) {
		if err := h.app.agents.IgnoreAgent(hc.AgentID); err != nil {
			return err
		}
	}
	h.app.hub.Disconnect(id)
	return h.app.store.DeleteHost(id)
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
	return h.app.hub.TrustHost(id)
}

// summary builds the safe view of a host.
func (a *App) summary(hc HostConfig) HostSummary {
	protocol := hostproto.NormalizeProtocol(hc.Protocol)
	label, keySource, passwordSource, credID, credName, hasKey := hostproto.Label(protocol), "", "", "", "", false
	username := ""
	hasPassword := false
	hasPassphrase := false
	hasRootPassword := false
	fingerprint := ""
	if protocol == ProtocolSSH {
		label, keySource, passwordSource, credID, credName, hasKey, _ = auth.Summary(a.store, hc)
		effective := auth.Resolve(a.store, hc)
		username = effective.Username
		hasPassword = a.store.Vault().Has(hostPasswordKey(hc.ID)) || a.store.HasTempPassword(hc.ID)
		hasPassphrase = a.store.Vault().Has(hostPassphraseKey(hc.ID))
		hasRootPassword = a.store.Vault().Has(hostRootPasswordKey(hc.ID))
		fingerprint = a.store.KnownHost(hostAddress(hc))
	} else if protocol == ProtocolFTP {
		username = hc.Username
		hasPassword = a.store.Vault().Has(hostPasswordKey(hc.ID))
		if hasPassword {
			passwordSource = "host"
		}
	}
	return HostSummary{
		ID:                hc.ID,
		Name:              hc.Name,
		Protocol:          protocol,
		Address:           hc.Address,
		Port:              hc.Port,
		SerialPort:        hc.SerialPort,
		SerialBaud:        hc.SerialBaud,
		SerialDataBits:    hc.SerialDataBits,
		SerialStopBits:    hc.SerialStopBits,
		SerialParity:      hc.SerialParity,
		SerialFlow:        hc.SerialFlow,
		Username:          username,
		StoredUsername:    hc.Username,
		CredentialID:      hc.CredentialID,
		CredentialName:    credName,
		Group:             hc.Group,
		AuthMode:          hc.AuthMode,
		KeyPath:           hc.KeyPath,
		CertificatePath:   hc.CertificatePath,
		ProxyJump:         hc.ProxyJump,
		FTPS:              hc.FTPS,
		KeepAliveInterval: hc.KeepAliveInterval,
		KeepAliveCountMax: hc.KeepAliveCountMax,
		KeepAliveDisabled: hc.KeepAliveDisabled,
		LoginBlockID:      hc.LoginBlockID,
		AgentID:           hc.AgentID,
		HasPassword:       hasPassword,
		HasKeyPassphrase:  hasPassphrase,
		HasKey:            hasKey,
		HasRootPassword:   hasRootPassword,
		AuthLabel:         label,
		KeySource:         keySource,
		PasswordSource:    passwordSource,
		UsesDefault:       credID != "" && credID == a.store.Settings().DefaultCredentialID,
		Fingerprint:       fingerprint,
		AutoTrustHostKey:  hc.AutoTrustHostKey,
	}
}
