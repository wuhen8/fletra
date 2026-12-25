package ui

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/wuhen8/fletra/internal/hostproto"
)

func (d *desk) saveHost() {
	f := &d.hostForm
	f.Err = ""
	seq := d.hostFormSeq
	hostID := f.ID
	protocol := hostproto.NormalizeProtocol(f.Protocol)
	if protocol == ProtocolAgent {
		if hostID == "" {
			f.Err = L("Agent 由 MQTT 自动发现，不能手动新建")
			return
		}
		name := strings.TrimSpace(f.Name)
		if name == "" {
			f.Err = L("请填写名称")
			return
		}
		group := strings.TrimSpace(f.Group)
		go func() {
			defer d.recoverBackground("ui_host")
			err := d.app.Agents.UpdateAgentMeta(hostID, name, group)
			if err != nil {
				d.updateModal(func() {
					if d.hostFormSeq == seq && d.hostModal {
						d.hostForm.Err = err.Error()
					} else {
						d.toastErr(err.Error())
					}
				})
				return
			}
			d.update(func() {
				d.reloadHosts()
				if d.hostFormSeq == seq {
					d.closeModal(&d.hostModal)
				}
				d.toast(L("Agent 主机已保存"))
			})
		}()
		return
	}
	addr := strings.TrimSpace(f.Address)
	serialDevice := strings.TrimSpace(f.SerialPort)
	port := 0
	if protocol == ProtocolSerial {
		if serialDevice == "" {
			f.Err = L("请填写串口设备")
			return
		}
	} else {
		if addr == "" {
			f.Err = L("请填写主机地址")
			return
		}
		port = hostproto.DefaultPort(protocol)
		if strings.TrimSpace(f.Port) != "" {
			p, err := strconv.Atoi(strings.TrimSpace(f.Port))
			if err != nil || p < 1 || p > 65535 {
				f.Err = L("端口需在 1 到 65535 之间")
				return
			}
			port = p
		}
	}
	serialBaud, serialBits, serialStop := 115200, 8, 1
	if protocol == ProtocolSerial {
		var err error
		if serialBaud, err = strconv.Atoi(valueOr(strings.TrimSpace(f.SerialBaud), "115200")); err != nil {
			f.Err = L("不支持的串口波特率")
			return
		}
		if serialBits, err = strconv.Atoi(valueOr(strings.TrimSpace(f.SerialDataBits), "8")); err != nil {
			f.Err = L("串口数据位需为 5–8，停止位需为 1 或 2")
			return
		}
		if serialStop, err = strconv.Atoi(valueOr(strings.TrimSpace(f.SerialStopBits), "1")); err != nil {
			f.Err = L("串口数据位需为 5–8，停止位需为 1 或 2")
			return
		}
	}
	passwordChanged := f.Password != "" || f.ClearPassword
	passphraseChanged := f.Passphrase != "" || f.ClearPassphrase
	rootPasswordChanged := f.RootPassword != "" || f.ClearRootPassword
	keepAliveInterval := 30
	keepAliveDisabled := false
	keepAliveCountMax := 3
	if protocol == ProtocolSSH {
		if raw := strings.TrimSpace(f.KeepAliveInterval); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 || n > 86400 {
				f.Err = L("保活间隔需在 0 到 86400 秒之间")
				return
			}
			if n == 0 {
				keepAliveDisabled = true
			} else {
				keepAliveInterval = n
			}
		}
		if raw := strings.TrimSpace(f.KeepAliveCountMax); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 || n > 100 {
				f.Err = L("保活失败次数需在 1 到 100 之间")
				return
			}
			keepAliveCountMax = n
		}
	}
	if f.ClearPassword {
		f.Password = ""
	}
	if f.ClearPassphrase {
		f.Passphrase = ""
	}
	if f.ClearRootPassword {
		f.RootPassword = ""
	}
	proxyPort := 0
	if s := strings.TrimSpace(f.ProxyPort); s != "" {
		v, err := strconv.Atoi(s)
		if err != nil || v < 1 || v > 65535 {
			d.hostForm.Err = L("代理端口需在 1 到 65535 之间")
			d.invalidateModalBody()
			return
		}
		proxyPort = v
	}
	in := HostInput{
		ID:                   f.ID,
		Name:                 strings.TrimSpace(f.Name),
		Protocol:             protocol,
		Address:              addr,
		Port:                 port,
		SerialPort:           serialDevice,
		SerialBaud:           serialBaud,
		SerialDataBits:       serialBits,
		SerialStopBits:       serialStop,
		SerialParity:         strings.ToLower(strings.TrimSpace(valueOr(f.SerialParity, SerialParityNone))),
		SerialFlow:           strings.ToLower(strings.TrimSpace(valueOr(f.SerialFlow, SerialFlowNone))),
		Username:             strings.TrimSpace(f.Username),
		CredentialID:         f.CredentialID,
		Group:                strings.TrimSpace(f.Group),
		AuthMode:             f.AuthMode,
		KeyPath:              strings.TrimSpace(f.KeyPath),
		CertificatePath:      strings.TrimSpace(f.CertificatePath),
		ProxyJump:            strings.TrimSpace(f.ProxyJump),
		ProxyCommand:         strings.TrimSpace(f.ProxyCommand),
		ProxyCommandEnabled:  f.ProxyCommandEnabled,
		ProxyType:            strings.TrimSpace(f.ProxyType),
		ProxyAddress:         strings.TrimSpace(f.ProxyAddress),
		ProxyPort:            proxyPort,
		ProxyUsername:        strings.TrimSpace(f.ProxyUsername),
		ProxyPassword:        f.ProxyPassword,
		ProxyPasswordChanged: strings.TrimSpace(f.ProxyPassword) != "" || f.ClearProxyPassword,
		FTPS:                 f.FTPS,
		KeepAliveInterval:    keepAliveInterval,
		KeepAliveCountMax:    keepAliveCountMax,
		KeepAliveDisabled:    keepAliveDisabled,
		LoginBlockID:         strings.TrimSpace(f.LoginBlockID),
		Password:             f.Password,
		PasswordChanged:      passwordChanged,
		RootPassword:         f.RootPassword,
		RootPasswordChanged:  rootPasswordChanged,
		KeyPassphrase:        f.Passphrase,
		KeyPassphraseChanged: passphraseChanged,
	}
	if protocol != ProtocolSSH {
		in.CredentialID = ""
		in.AuthMode = AuthAuto
		in.KeyPath = ""
		in.CertificatePath = ""
		in.ProxyJump = ""
		in.ProxyCommand = ""
		in.ProxyCommandEnabled = false
		in.ProxyType = ""
		in.ProxyAddress = ""
		in.ProxyPort = 0
		in.ProxyUsername = ""
		in.ProxyPassword = ""
		in.ProxyPasswordChanged = false
		in.FTPS = false
		in.KeepAliveInterval = 0
		in.KeepAliveCountMax = 0
		in.KeepAliveDisabled = false
		in.LoginBlockID = ""
		in.RootPassword = ""
		in.RootPasswordChanged = false
		in.KeyPassphrase = ""
		in.KeyPassphraseChanged = false
		if protocol != ProtocolFTP {
			in.Username = ""
			in.Password = ""
			in.PasswordChanged = false
		}
	}
	if strings.TrimSpace(in.CredentialID) != "" {
		// The credential owns username, password and key material. Clear
		// stale host-level values so removing the credential later cannot
		// silently fall back to an old identity.
		in.Username = ""
		in.AuthMode = AuthAuto
		in.KeyPath = ""
		in.CertificatePath = ""
		in.Password = ""
		in.PasswordChanged = true
		in.KeyPassphrase = ""
		in.KeyPassphraseChanged = true
	}
	sameForm := func() bool { return d.hostFormSeq == seq && d.hostModal }
	go func() {
		defer d.recoverBackground("ui_host")
		out, err := NewHosts(d.app).Save(in)
		if err != nil {
			d.updateModal(func() {
				if sameForm() {
					d.hostForm.Err = err.Error()
				} else {
					d.toastErr(err.Error())
				}
			})
			return
		}
		d.update(func() {
			d.reloadHosts()
			if hostID == "" {
				d.current = out.ID
			}
			if sameForm() {
				d.closeModal(&d.hostModal)
			}
			d.toast(L("主机已保存"))
			if hostID != "" {
				d.screen = screenHost
				d.current = out.ID
			}
		})
	}()
}

var mygoDialogOpenFile = func(opts mygo.OpenDialogOptions) ([]string, error) {
	return mygo.Dialog.Open(opts)
}

func (d *desk) pickCertificate(target *string, valid func() bool) {
	go func() {
		defer d.recoverBackground("ui_host")
		paths, err := mygoDialogOpenFile(mygo.OpenDialogOptions{
			Parent: d.win,
			Title:  L("选择 SSH 证书"),
			Filters: []mygo.FileFilter{
				{Name: L("OpenSSH 证书"), Extensions: []string{"pub", "*"}},
			},
			ShowHiddenFiles: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		d.updateModal(func() {
			if valid == nil || valid() {
				*target = paths[0]
			}
		})
	}()
}

func (d *desk) pickKey(target *string, valid func() bool) {
	go func() {
		defer d.recoverBackground("ui_host")
		paths, err := mygoDialogOpenFile(mygo.OpenDialogOptions{
			Parent: d.win,
			Title:  L("选择私钥文件"),
			Filters: []mygo.FileFilter{
				{Name: L("私钥"), Extensions: []string{"pem", "key", "ppk", "*"}},
			},
			ShowHiddenFiles: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		d.updateModal(func() {
			if valid == nil || valid() {
				*target = paths[0]
			}
		})
	}()
}

func (d *desk) confirmDeleteHost(h HostSummary) {
	d.confirmDeleteHosts([]string{h.ID})
}
