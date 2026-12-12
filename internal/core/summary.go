package core

import (
	"github.com/wuhen8/fletra/internal/auth"
	"github.com/wuhen8/fletra/internal/hostproto"
)

func (a *App) Summary(hc HostConfig) HostSummary {
	protocol := hostproto.NormalizeProtocol(hc.Protocol)
	label, keySource, passwordSource, credID, credName, hasKey := hostproto.Label(protocol), "", "", "", "", false
	username := ""
	hasPassword := false
	hasPassphrase := false
	hasRootPassword := false
	fingerprint := ""
	if protocol == ProtocolSSH {
		label, keySource, passwordSource, credID, credName, hasKey, _ = auth.Summary(a.Store, hc)
		effective := auth.Resolve(a.Store, hc)
		username = effective.Username
		hasPassword = a.Store.Vault().Has(hostPasswordKey(hc.ID)) || a.Store.HasTempPassword(hc.ID)
		hasPassphrase = a.Store.Vault().Has(hostPassphraseKey(hc.ID))
		hasRootPassword = a.Store.Vault().Has(hostRootPasswordKey(hc.ID))
		fingerprint = a.Store.KnownHost(hostAddress(hc))
	} else if protocol == ProtocolFTP {
		username = hc.Username
		hasPassword = a.Store.Vault().Has(hostPasswordKey(hc.ID))
		if hasPassword {
			passwordSource = "host"
		}
	}
	return HostSummary{
		ID:                  hc.ID,
		Name:                hc.Name,
		Protocol:            protocol,
		Address:             hc.Address,
		Port:                hc.Port,
		SerialPort:          hc.SerialPort,
		SerialBaud:          hc.SerialBaud,
		SerialDataBits:      hc.SerialDataBits,
		SerialStopBits:      hc.SerialStopBits,
		SerialParity:        hc.SerialParity,
		SerialFlow:          hc.SerialFlow,
		Username:            username,
		StoredUsername:      hc.Username,
		CredentialID:        hc.CredentialID,
		CredentialName:      credName,
		Group:               hc.Group,
		AuthMode:            hc.AuthMode,
		KeyPath:             hc.KeyPath,
		CertificatePath:     hc.CertificatePath,
		ProxyJump:           hc.ProxyJump,
		ProxyCommand:        hc.ProxyCommand,
		ProxyCommandEnabled: hc.ProxyCommandEnabled,
		ProxyType:           hc.ProxyType,
		ProxyAddress:        hc.ProxyAddress,
		ProxyPort:           hc.ProxyPort,
		ProxyUsername:       hc.ProxyUsername,
		HasProxyPassword:    hc.ProxyType != "" && a.Store.Vault().Has(hostProxyPasswordKey(hc.ID)),
		FTPS:                hc.FTPS,
		KeepAliveInterval:   hc.KeepAliveInterval,
		KeepAliveCountMax:   hc.KeepAliveCountMax,
		KeepAliveDisabled:   hc.KeepAliveDisabled,
		LoginBlockID:        hc.LoginBlockID,
		AgentID:             hc.AgentID,
		HasPassword:         hasPassword,
		HasKeyPassphrase:    hasPassphrase,
		HasKey:              hasKey,
		HasRootPassword:     hasRootPassword,
		AuthLabel:           label,
		KeySource:           keySource,
		PasswordSource:      passwordSource,
		UsesDefault:         credID != "" && credID == a.Store.Settings().DefaultCredentialID,
		Fingerprint:         fingerprint,
		AutoTrustHostKey:    hc.AutoTrustHostKey,
	}
}
