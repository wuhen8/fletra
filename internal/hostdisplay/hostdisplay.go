package hostdisplay

import (
	"fmt"
	"strings"

	"github.com/wuhen8/fletra/internal/hostproto"
	"github.com/wuhen8/fletra/internal/i18n"
	"github.com/wuhen8/fletra/internal/model"
)

// ShortFingerprint trims a long key fingerprint for compact display.
func ShortFingerprint(fp string) string {
	if fp == "" {
		return i18n.L("尚未记录")
	}
	if len(fp) > 28 {
		return fp[:28] + "…"
	}
	return fp
}

// Addr renders a host endpoint without the protocol prefix.
func Addr(h model.HostSummary) string {
	switch hostproto.ProtocolOf(h) {
	case model.ProtocolSerial:
		return h.SerialPort
	case model.ProtocolAgent:
		return valueOr(h.Address, i18n.L("等待 Agent 上报"))
	case model.ProtocolTelnet:
		if h.Port == 0 || h.Port == 23 {
			return h.Address
		}
		return fmt.Sprintf("%s:%d", h.Address, h.Port)
	case model.ProtocolFTP:
		if h.Port == 0 || h.Port == 21 {
			return h.Address
		}
		return fmt.Sprintf("%s:%d", h.Address, h.Port)
	default:
		if h.Port == 0 || h.Port == 22 {
			return h.Address
		}
		return fmt.Sprintf("%s:%d", h.Address, h.Port)
	}
}

// Login renders user@endpoint, or endpoint alone when no username is needed.
func Login(h model.HostSummary) string {
	if hostproto.ProtocolOf(h) == model.ProtocolSerial {
		return Addr(h)
	}
	if hostproto.ProtocolOf(h) == model.ProtocolAgent {
		return "MQTT · " + Addr(h)
	}
	if h.Username == "" {
		if hostproto.ProtocolOf(h) == model.ProtocolFTP {
			return i18n.L("匿名") + "@" + Addr(h)
		}
		return Addr(h)
	}
	return h.Username + "@" + Addr(h)
}

// ProtocolLine is the compact secondary label under a host name.
func ProtocolLine(h model.HostSummary) string {
	switch hostproto.ProtocolOf(h) {
	case model.ProtocolSerial:
		return hostproto.Label(h.Protocol) + " · " + Login(h) + " · " + hostproto.SerialSettingsLine(h)
	case model.ProtocolTelnet:
		return hostproto.Label(h.Protocol) + " · " + Login(h)
	case model.ProtocolFTP:
		return hostproto.Label(h.Protocol) + " · " + Login(h)
	case model.ProtocolAgent:
		return hostproto.Label(h.Protocol) + " · " + Login(h)
	default:
		line := Login(h)
		if h.ProxyJump != "" {
			line += " · " + i18n.L("跳板机") + " " + h.ProxyJump
		}
		if h.ProxyCommand != "" {
			line += " · " + i18n.L("代理命令") + " " + ProxyCommandStatus(h)
		}
		if h.ProxyType != "" {
			port := h.ProxyPort
			if port == 0 {
				port = 1080
			}
			line += " · " + i18n.L("代理") + " " + strings.ToUpper(h.ProxyType) + " " + fmt.Sprintf("%s:%d", h.ProxyAddress, port)
		}
		return line
	}
}

func ProxyCommandStatus(h model.HostSummary) string {
	if h.ProxyCommandEnabled {
		return i18n.L("已启用")
	}
	return i18n.L("待确认")
}

func AuthShort(h model.HostSummary) string {
	if hostproto.ProtocolOf(h) != model.ProtocolSSH {
		return hostproto.Label(h.Protocol)
	}
	switch {
	case h.CredentialID != "":
		return i18n.L("凭据")
	case h.HasKey:
		return i18n.L("密钥")
	case h.HasPassword:
		return i18n.L("密码")
	case h.UsesDefault:
		return i18n.L("默认凭据")
	default:
		return i18n.L("未配置")
	}
}

func AuthModeLabel(mode string) string {
	switch mode {
	case model.AuthPassword:
		return i18n.L("仅密码")
	case model.AuthKey:
		return i18n.L("仅密钥")
	default:
		return i18n.L("自动")
	}
}

func ResultAuthLabel(r model.ConnectResult) string {
	kind := i18n.L("密码")
	if r.Auth == "key" {
		kind = i18n.L("密钥")
	}
	source := i18n.L("主机")
	if r.AuthSource == "default" {
		source = i18n.L("默认")
	}
	if r.AuthSource == "" {
		return kind
	}
	return kind + " · " + source
}

func valueOr(v, fallback string) string {
	if v != "" {
		return v
	}
	return fallback
}
