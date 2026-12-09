package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
)

// The small icon set the interface uses. Keeping them inline avoids an
// embedded asset directory and keeps the app a single Go binary.
func makeIcon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

var (
	iconServer      = makeIcon(`<rect x="3" y="4" width="18" height="7" rx="2"/><rect x="3" y="13" width="18" height="7" rx="2"/><path d="M7 7.5h.01M7 16.5h.01"/>`)
	iconTerminal    = makeIcon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="m7 9 3 3-3 3"/><path d="M13 15h4"/>`)
	iconFolder      = makeIcon(`<path d="M3 7a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"/>`)
	iconFTP         = makeIcon(`<path d="M3 7a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"/><path d="M12 16v-7"/><path d="m9.5 11.5 2.5-2.5 2.5 2.5"/>`)
	iconFolderPlus  = makeIcon(`<path d="M3 7a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"/><path d="M12 10v6M9 13h6"/>`)
	iconFile        = makeIcon(`<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8Z"/><path d="M14 3v5h5"/>`)
	iconUpload      = makeIcon(`<path d="M12 16V4"/><path d="m7 9 5-5 5 5"/><path d="M5 20h14"/>`)
	iconDownload    = makeIcon(`<path d="M12 4v12"/><path d="m7 11 5 5 5-5"/><path d="M5 20h14"/>`)
	iconPlus        = makeIcon(`<path d="M12 5v14M5 12h14"/>`)
	iconSearch      = makeIcon(`<circle cx="11" cy="11" r="6"/><path d="m16 16 4 4"/>`)
	iconKey         = makeIcon(`<circle cx="8" cy="8" r="4"/><path d="m11 11 8 8"/><path d="m16 16 2-2"/><path d="m18 18 2-2"/>`)
	iconLock        = makeIcon(`<rect x="5" y="10" width="14" height="10" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3"/>`)
	iconTrash       = makeIcon(`<path d="M4 7h16"/><path d="M9 7V5h6v2"/><path d="m6 7 1 13h10l1-13"/><path d="M10 11v5M14 11v5"/>`)
	iconEdit        = makeIcon(`<path d="M4 20h4l11-11a2 2 0 0 0-4-4L4 16Z"/><path d="m13 5 4 4"/>`)
	iconRefresh     = makeIcon(`<path d="M20 7v5h-5"/><path d="M4 17v-5h5"/><path d="M6 8a7 7 0 0 1 11-1l3 4"/><path d="M18 16a7 7 0 0 1-11 1l-3-4"/>`)
	iconX           = makeIcon(`<path d="m6 6 12 12M18 6 6 18"/>`)
	iconChevron     = makeIcon(`<path d="m9 6 6 6-6 6"/>`)
	iconChevronLeft = makeIcon(`<path d="m15 6-6 6 6 6"/>`)
	iconChevronDown = makeIcon(`<path d="m6 9 6 6 6-6"/>`)
	iconChevronUp   = makeIcon(`<path d="m6 15 6-6 6 6"/>`)
	iconCheck       = makeIcon(`<path d="m5 12 5 5 9-10"/>`)
	iconAlert       = makeIcon(`<path d="M12 3 2 20h20Z"/><path d="M12 9v5M12 17h.01"/>`)
	iconPlug        = makeIcon(`<path d="M9 7V3M15 7V3"/><path d="M6 7h12v3a6 6 0 0 1-12 0Z"/><path d="M12 16v5"/>`)
	iconSettings    = makeIcon(`<circle cx="12" cy="12" r="3"/><path d="M12 2v3M12 19v3M2 12h3M19 12h3M4.9 4.9l2.1 2.1M17 17l2.1 2.1M19.1 4.9 17 7M7 17l-2.1 2.1"/>`)
	iconPlay        = makeIcon(`<path d="m8 5 11 7-11 7Z"/>`)
	iconPause       = makeIcon(`<path d="M9 5v14M15 5v14"/>`)
	iconStop        = makeIcon(`<rect x="6" y="6" width="12" height="12" rx="2"/>`)
	iconLayers      = makeIcon(`<path d="m12 3 9 5-9 5-9-5Z"/><path d="m3 12 9 5 9-5"/><path d="m3 16 9 5 9-5"/>`)
	iconUser        = makeIcon(`<circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/>`)
	iconShield      = makeIcon(`<path d="M12 3 5 6v5c0 5 3 8 7 10 4-2 7-5 7-10V6Z"/><path d="m9 12 2 2 4-4"/>`)
	iconHome        = makeIcon(`<path d="m3 11 9-8 9 8"/><path d="M5 10v10h14V10"/><path d="M10 20v-5h4v5"/>`)
	iconArrowLeft   = makeIcon(`<path d="M19 12H5"/><path d="m11 6-6 6 6 6"/>`)
	iconCopy        = makeIcon(`<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V5a1 1 0 0 0-1-1H5a1 1 0 0 0-1 1v10a1 1 0 0 0 1 1h3"/>`)
	iconPaste       = makeIcon(`<rect x="5" y="4" width="14" height="17" rx="2"/><path d="M9 4V3h6v1"/><path d="M12 9v6"/><path d="m9 12 3 3 3-3"/>`)
	iconMore        = makeIcon(`<circle cx="5" cy="12" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/>`)
	iconSend        = makeIcon(`<path d="m22 2-7 20-4-9-9-4Z"/><path d="m22 2-11 11"/>`)
	iconNetwork     = makeIcon(`<circle cx="12" cy="12" r="3"/><circle cx="5" cy="5" r="2"/><circle cx="19" cy="5" r="2"/><circle cx="5" cy="19" r="2"/><circle cx="19" cy="19" r="2"/><path d="m7 7 3 3M17 7l-3 3M7 17l3-3M17 17l-3-3"/>`)
	iconActivity    = makeIcon(`<path d="M3 12h4l2-6 4 12 2-6h6"/>`)
	iconEyeOff      = makeIcon(`<path d="m3 3 18 18"/><path d="M10.6 10.6a2 2 0 0 0 2.8 2.8"/><path d="M9.4 5.4A10 10 0 0 1 12 5c5 0 9 5 9 7a12 12 0 0 1-2.6 3.2"/><path d="M6.6 6.6A12 12 0 0 0 3 12c0 2 4 7 9 7a10 10 0 0 0 4-1"/>`)
	iconTransfer    = makeIcon(`<path d="M4 8h16"/><path d="m7 5-3 3 3 3"/><path d="M20 16H4"/><path d="m17 13 3 3-3 3"/>`)
	iconCode        = makeIcon(`<path d="m8 9-3 3 3 3"/><path d="m16 9 3 3-3 3"/><path d="m14 4-4 16"/>`)
	iconKeyboard    = makeIcon(`<rect x="2" y="6" width="20" height="12" rx="2"/><path d="M6 10h.01M10 10h.01M14 10h.01M18 10h.01M6 14h.01M18 14h.01M9 14h6"/>`)
	iconGlobe       = makeIcon(`<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.5 3 3.8 6 3.8 9s-1.3 6-3.8 9M12 3c-2.5 3-3.8 6-3.8 9s1.3 6 3.8 9"/>`)
	iconSun         = makeIcon(`<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M2 12h2M20 12h2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M19.1 4.9l-1.4 1.4M6.3 17.7l-1.4 1.4"/>`)
)

func card(c *ui.Context, fn func()) ui.Element {
	t := c.Theme()
	return ui.Column(c).Padding(18).Gap(12).Radius(16).
		Background(t.Surface).Border(1, t.Border).Shadow(0, 6, 20, 0, ui.RGBA(24, 21, 30, 0.06)).Children(fn)
}

func cardFlat(c *ui.Context, fn func()) ui.Element {
	t := c.Theme()
	return ui.Column(c).Padding(14).Gap(10).Radius(14).
		Background(t.Surface).Border(1, t.Border).Children(fn)
}

func sectionTitle(c *ui.Context, title, subtitle string) {
	t := c.Theme()
	ui.Column(c).Gap(3).Children(func() {
		ui.Text(c, title).FontSize(15).Bold()
		if subtitle != "" {
			ui.Text(c, subtitle).FontSize(12).TextColor(t.TextMuted)
		}
	})
}

func muted(c *ui.Context, s string) {
	ui.Text(c, s).FontSize(12).TextColor(c.Theme().TextMuted)
}

func statusColor(c *ui.Context, status string) ui.Color {
	t := c.Theme()
	switch status {
	case "connected", "online", "ok", "done", "exit", "success":
		if status == "exit" {
			return t.TextMuted
		}
		return t.Success
	case "connecting", "start", "running", "stopping", "uploading":
		return t.Warning
	case "error", "failed", "partial":
		return t.Danger
	case "ran":
		return t.Accent
	default:
		return t.TextMuted
	}
}

func statusDot(c *ui.Context, status string, size float32) ui.Element {
	return ui.Box(c).Size(size, size).Radius(size / 2).Background(statusColor(c, status))
}

// hostProtocolAccent keeps protocol hues away from the status palette: green,
// amber and red stay reserved for connectivity, so a coloured tile never reads
// as a connection state.
func hostProtocolAccent(c *ui.Context, protocol string) ui.Color {
	if c.Theme().Dark {
		switch hostproto.NormalizeProtocol(protocol) {
		case ProtocolTelnet:
			return ui.Hex("#A3B5CA")
		case ProtocolSerial:
			return ui.Hex("#62C0D7")
		case ProtocolFTP:
			return ui.Hex("#BFA0DF")
		case ProtocolAgent:
			return ui.Hex("#DE9AB4")
		default:
			return ui.Hex("#85ADF0")
		}
	}
	switch hostproto.NormalizeProtocol(protocol) {
	case ProtocolTelnet:
		return ui.Hex("#5F728A")
	case ProtocolSerial:
		return ui.Hex("#2A7F99")
	case ProtocolFTP:
		return ui.Hex("#7952A2")
	case ProtocolAgent:
		return ui.Hex("#A75B78")
	default:
		return ui.Hex("#3E70C0")
	}
}

func hostProtocolIcon(protocol string) *ui.SVG {
	switch hostproto.NormalizeProtocol(protocol) {
	case ProtocolTelnet:
		return iconGlobe
	case ProtocolSerial:
		return iconPlug
	case ProtocolFTP:
		return iconFTP
	case ProtocolAgent:
		return iconNetwork
	default:
		return iconTerminal
	}
}

// hostPresence returns the dot colour and whether the dot is filled. Hollow
// grey rings read as absent at a glance; only present states get a solid,
// brighter dot.
func hostPresence(c *ui.Context, status string) (ui.Color, bool) {
	t := c.Theme()
	switch status {
	case "connected", "online":
		if t.Dark {
			return ui.Hex("#67D98C"), true
		}
		return ui.Hex("#2E9C58"), true
	case "connecting":
		return t.Warning, true
	case "error", "failed":
		return t.Danger, true
	case "waiting":
		return t.Warning, false
	default:
		return t.TextMuted, false
	}
}

func hostPresenceColor(c *ui.Context, status string) ui.Color {
	col, _ := hostPresence(c, status)
	return col
}

func hostPresenceDot(c *ui.Context, status string) ui.Element {
	color, filled := hostPresence(c, status)
	dot := ui.Box(c).Size(7, 7).Radius(3.5)
	if filled {
		dot.Background(color)
	} else {
		dot.Border(1, color.Alpha(0.55))
	}
	return dot
}

// hostProtocolTile is the compact protocol identity used by host lists. A
// badge puts presence on the tile's bottom-right corner so the row keeps a
// single leading mark instead of a dot plus an icon. Table rows omit the
// badge because they already have a dedicated status column.
func hostProtocolTile(c *ui.Context, protocol, status string, withStatus bool) ui.Element {
	t := c.Theme()
	accent := hostProtocolAccent(c, protocol)
	tile := ui.Box(c).Size(22, 22).Radius(7).
		Background(accent.Alpha(0.11)).Border(1, accent.Alpha(0.22)).
		Label(hostproto.Label(protocol)).Tooltip(hostproto.Label(protocol))
	if withStatus {
		tile = tile.Label(hostproto.Label(protocol) + " · " + statusText(status)).
			Tooltip(hostproto.Label(protocol) + " · " + statusText(status))
		if status == "connected" || status == "online" {
			presence := hostPresenceColor(c, status)
			tile.Border(1.35, presence.Alpha(0.62)).Shadow(0, 0, 7, 0, presence.Alpha(0.14))
		}
	}
	return tile.Children(func() {
		ui.Row(c).FillWidth().FillHeight().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, hostProtocolIcon(protocol)).Size(12, 12).TextColor(accent)
		})
		if !withStatus {
			return
		}
		color, filled := hostPresence(c, status)
		badge := ui.Box(c).Size(9, 9).Radius(4.5).Absolute().Right(-2).Bottom(-2).Border(1.5, t.Surface)
		if filled {
			badge.Background(color).Shadow(0, 0, 6, 0, color.Alpha(0.42))
		} else {
			badge.Background(t.Surface).Border(1.5, t.TextMuted.Alpha(0.50))
		}
	})
}

func pill(c *ui.Context, text string, color ui.Color) ui.Element {
	el := ui.Row(c).Gap(5).AlignItems(ui.Center).Padding(3, 8).Radius(999).
		Background(color.Alpha(0.12)).Children(func() {
		ui.Text(c, text).FontSize(11).TextColor(color)
	})
	return el
}

const (
	iconButtonSize = float32(34)
	iconButtonIcon = float32(16)
)

// iconButton is a square, icon-only button. The explicit size, zero padding
// and centered layout keep the glyph optically in the middle at every call
// site instead of letting the button's text padding decide its shape.
func iconButton(c *ui.Context, icon *ui.SVG, label string) ui.Element {
	return iconButtonSized(c, icon, label, iconButtonSize, iconButtonIcon)
}

// iconButtonSmall is the compact variant for dense rows such as removable
// attachment/path chips. It is square too and keeps the same optical center.
func iconButtonSmall(c *ui.Context, icon *ui.SVG, label string) ui.Element {
	return iconButtonSized(c, icon, label, 24, 12)
}

func iconButtonSized(c *ui.Context, icon *ui.SVG, label string, size, glyph float32) ui.Element {
	t := c.Theme()
	return ui.Button(c, "").Label(label).Tooltip(label).
		Size(size, size).Padding(0).Border(0, t.Border).TextColor(t.TextMuted).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Icon(c, icon).Size(glyph, glyph)
	})
}

func labeledIconButton(c *ui.Context, icon *ui.SVG, label string) ui.Element {
	return ui.Button(c, "").Label(label).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Row(c).Gap(6).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, icon).Size(15, 15)
			ui.Text(c, label).FontSize(13)
		})
	})
}

func primaryIconButton(c *ui.Context, icon *ui.SVG, label string) ui.Element {
	return ui.PrimaryButton(c, "").AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Row(c).Gap(6).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, icon).Size(15, 15)
			ui.Text(c, label).FontSize(13)
		})
	})
}

func fieldLabel(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s).FontSize(12).TextColor(c.Theme().TextMuted)
}

func divider(c *ui.Context) {
	ui.Box(c).Height(1).FillWidth().Background(c.Theme().Border)
}

func formatSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	v := float64(n)
	for _, u := range units {
		v /= 1024
		if v < 1024 || u == "TB" {
			if v >= 10 {
				return fmt.Sprintf("%.0f %s", v, u)
			}
			return fmt.Sprintf("%.1f %s", v, u)
		}
	}
	return fmt.Sprintf("%d B", n)
}

func formatWhen(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	now := time.Now()
	if now.Sub(t) < 24*time.Hour {
		return t.Format("15:04")
	}
	if t.Year() == now.Year() {
		return t.Format("01-02 15:04")
	}
	return t.Format("2006-01-02")
}

func shortFingerprint(fp string) string {
	if fp == "" {
		return L("尚未记录")
	}
	if len(fp) > 28 {
		return fp[:28] + "…"
	}
	return fp
}

func hostAddr(h HostSummary) string {
	switch hostproto.ProtocolOf(h) {
	case ProtocolSerial:
		return h.SerialPort
	case ProtocolAgent:
		return valueOr(h.Address, L("等待 Agent 上报"))
	case ProtocolTelnet:
		if h.Port == 0 || h.Port == 23 {
			return h.Address
		}
		return fmt.Sprintf("%s:%d", h.Address, h.Port)
	case ProtocolFTP:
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

func hostLogin(h HostSummary) string {
	if hostproto.ProtocolOf(h) == ProtocolSerial {
		return hostAddr(h)
	}
	if hostproto.ProtocolOf(h) == ProtocolAgent {
		return "MQTT · " + hostAddr(h)
	}
	if h.Username == "" {
		if hostproto.ProtocolOf(h) == ProtocolFTP {
			return L("匿名") + "@" + hostAddr(h)
		}
		return hostAddr(h)
	}
	return h.Username + "@" + hostAddr(h)
}

// hostProtocolLine is the compact secondary label under a host name.
func hostProtocolLine(h HostSummary) string {
	switch hostproto.ProtocolOf(h) {
	case ProtocolSerial:
		return hostproto.Label(h.Protocol) + " · " + hostLogin(h) + " · " + hostproto.SerialSettingsLine(h)
	case ProtocolTelnet:
		return hostproto.Label(h.Protocol) + " · " + hostLogin(h)
	case ProtocolFTP:
		return hostproto.Label(h.Protocol) + " · " + hostLogin(h)
	case ProtocolAgent:
		return hostproto.Label(h.Protocol) + " · " + hostLogin(h)
	default:
		return hostLogin(h)
	}
}

func authShort(h HostSummary) string {
	if hostproto.ProtocolOf(h) != ProtocolSSH {
		return hostproto.Label(h.Protocol)
	}
	switch {
	case h.CredentialID != "":
		return L("凭据")
	case h.HasKey:
		return L("密钥")
	case h.HasPassword:
		return L("密码")
	case h.UsesDefault:
		return L("默认凭据")
	default:
		return L("未配置")
	}
}

func authModeLabel(mode string) string {
	switch mode {
	case AuthPassword:
		return L("仅密码")
	case AuthKey:
		return L("仅密钥")
	default:
		return L("自动")
	}
}

func resultAuthLabel(r ConnectResult) string {
	kind := L("密码")
	if r.Auth == "key" {
		kind = L("密钥")
	}
	source := L("主机")
	if r.AuthSource == "default" {
		source = L("默认")
	}
	if r.AuthSource == "" {
		return kind
	}
	return kind + " · " + source
}

func cleanTerminal(data []byte) string {
	s := string(data)
	// Strip the escape sequences a PTY emits; the console shows plain lines.
	s = stripOSC(s)
	s = stripCSI(s)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\x00", "")
	s = strings.ReplaceAll(s, "\x08", "")
	return s
}

func stripOSC(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == ']' {
			j := i + 2
			for j < len(s) {
				if s[j] == 0x07 {
					j++
					break
				}
				if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
					j += 2
					break
				}
				j++
			}
			i = j - 1
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func stripCSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != 0x1b {
			b.WriteByte(s[i])
			continue
		}
		if i+1 >= len(s) {
			break
		}
		switch s[i+1] {
		case '[':
			j := i + 2
			for j < len(s) && s[j] >= 0x30 && s[j] <= 0x3f {
				j++
			}
			for j < len(s) && s[j] >= 0x20 && s[j] <= 0x2f {
				j++
			}
			if j < len(s) {
				j++
			}
			i = j - 1
		case ']':
			// handled by stripOSC
		default:
			// Two-byte escape, such as (B for a character set.
			if i+1 < len(s) {
				i++
			}
		}
	}
	return b.String()
}
