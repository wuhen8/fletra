package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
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
	iconCheck       = makeIcon(`<path d="m5 12 5 5 9-10"/>`)
	iconAlert       = makeIcon(`<path d="M12 3 2 20h20Z"/><path d="M12 9v5M12 17h.01"/>`)
	iconPlug        = makeIcon(`<path d="M9 7V3M15 7V3"/><path d="M6 7h12v3a6 6 0 0 1-12 0Z"/><path d="M12 16v5"/>`)
	iconSettings    = makeIcon(`<circle cx="12" cy="12" r="3"/><path d="M12 2v3M12 19v3M2 12h3M19 12h3M4.9 4.9l2.1 2.1M17 17l2.1 2.1M19.1 4.9 17 7M7 17l-2.1 2.1"/>`)
	iconPlay        = makeIcon(`<path d="m8 5 11 7-11 7Z"/>`)
	iconPause       = makeIcon(`<path d="M9 5v14M15 5v14"/>`)
	iconStop        = makeIcon(`<rect x="6" y="6" width="12" height="12" rx="2"/>`)
	iconLayers      = makeIcon(`<path d="m12 3 9 5-9 5-9-5Z"/><path d="m3 12 9 5 9-5"/><path d="m3 16 9 5 9-5"/>`)
	iconShield      = makeIcon(`<path d="M12 3 5 6v5c0 5 3 8 7 10 4-2 7-5 7-10V6Z"/><path d="m9 12 2 2 4-4"/>`)
	iconHome        = makeIcon(`<path d="m3 11 9-8 9 8"/><path d="M5 10v10h14V10"/><path d="M10 20v-5h4v5"/>`)
	iconArrowLeft   = makeIcon(`<path d="M19 12H5"/><path d="m11 6-6 6 6 6"/>`)
	iconCopy        = makeIcon(`<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V5a1 1 0 0 0-1-1H5a1 1 0 0 0-1 1v10a1 1 0 0 0 1 1h3"/>`)
	iconNetwork     = makeIcon(`<circle cx="12" cy="12" r="3"/><circle cx="5" cy="5" r="2"/><circle cx="19" cy="5" r="2"/><circle cx="5" cy="19" r="2"/><circle cx="19" cy="19" r="2"/><path d="m7 7 3 3M17 7l-3 3M7 17l3-3M17 17l-3-3"/>`)
	iconActivity    = makeIcon(`<path d="M3 12h4l2-6 4 12 2-6h6"/>`)
	iconEyeOff      = makeIcon(`<path d="m3 3 18 18"/><path d="M10.6 10.6a2 2 0 0 0 2.8 2.8"/><path d="M9.4 5.4A10 10 0 0 1 12 5c5 0 9 5 9 7a12 12 0 0 1-2.6 3.2"/><path d="M6.6 6.6A12 12 0 0 0 3 12c0 2 4 7 9 7a10 10 0 0 0 4-1"/>`)
	iconTransfer    = makeIcon(`<path d="M4 8h16"/><path d="m7 5-3 3 3 3"/><path d="M20 16H4"/><path d="m17 13 3 3-3 3"/>`)
	iconCode        = makeIcon(`<path d="m8 9-3 3 3 3"/><path d="m16 9 3 3-3 3"/><path d="m14 4-4 16"/>`)
	iconKeyboard    = makeIcon(`<rect x="2" y="6" width="20" height="12" rx="2"/><path d="M6 10h.01M10 10h.01M14 10h.01M18 10h.01M6 14h.01M18 14h.01M9 14h6"/>`)
	iconGlobe       = makeIcon(`<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.5 3 3.8 6 3.8 9s-1.3 6-3.8 9M12 3c-2.5 3-3.8 6-3.8 9s1.3 6 3.8 9"/>`)
	iconSun         = makeIcon(`<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M2 12h2M20 12h2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M19.1 4.9l-1.4 1.4M6.3 17.7l-1.4 1.4"/>`)
)

func card(fn func()) ui.Element {
	return ui.Column().Style(style.Padding(18), style.Gap(12), style.Radius(16), style.Background(style.Palette.
		Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border), style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 20, Spread: 0, Color: style.RGBA(24, 21, 30, 0.06)})).Children(fn)
}

func cardFlat(fn func()) ui.Element {
	return ui.Column().Style(style.Padding(14), style.Gap(10), style.Radius(14), style.Background(style.Palette.
		Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border)).Children(fn)
}

func sectionTitle(title, subtitle string) {
	ui.Column().Style(style.Gap(3)).Children(func() {
		ui.Text(title).Style(style.FontSize(15), style.FontWeight(style.Bold))
		if subtitle != "" {
			ui.Text(subtitle).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		}
	})
}

func statusColor(status string) style.Color {
	switch status {
	case "connected", "online", "ok", "done", "exit", "success":
		if status == "exit" {
			return style.Palette.TextMuted
		}
		return style.Palette.Success
	case "connecting", "start", "running", "stopping", "uploading":
		return style.Palette.Warning
	case "error", "failed", "partial":
		return style.Palette.Danger
	case "ran":
		return style.Palette.Accent
	default:
		return style.Palette.TextMuted
	}
}

func statusDot(status string, size float32) ui.Element {
	// TODO(mygo 1.0): .Background(statusColor(status)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Box().Style(style.Width(size), style.Height(size), style.Radius(size/2), style.Background(statusColor(status)))
}

// hostProtocolAccent keeps protocol hues away from the status palette: green,
// amber and red stay reserved for connectivity, so a coloured tile never reads
// as a connection state.
func hostProtocolAccent(protocol string) style.Color {
	c := ui.Current()
	if c.Theme().Dark {
		switch hostproto.NormalizeProtocol(protocol) {
		case ProtocolTelnet:
			return style.Hex("#A3B5CA")
		case ProtocolSerial:
			return style.Hex("#62C0D7")
		case ProtocolFTP:
			return style.Hex("#BFA0DF")
		case ProtocolAgent:
			return style.Hex("#DE9AB4")
		default:
			return style.Hex("#85ADF0")
		}
	}
	switch hostproto.NormalizeProtocol(protocol) {
	case ProtocolTelnet:
		return style.Hex("#5F728A")
	case ProtocolSerial:
		return style.Hex("#2A7F99")
	case ProtocolFTP:
		return style.Hex("#7952A2")
	case ProtocolAgent:
		return style.Hex("#A75B78")
	default:
		return style.Hex("#3E70C0")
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
func hostPresence(status string) (style.Color, bool) {
	c := ui.Current()
	t := c.Theme()
	switch status {
	case "connected", "online":
		if t.Dark {
			return style.Hex("#67D98C"), true
		}
		return style.Hex("#2E9C58"), true
	case "connecting":
		return style.Palette.Warning, true
	case "error", "failed":
		return style.Palette.Danger, true
	case "waiting":
		return style.Palette.Warning, false
	default:
		return style.Palette.TextMuted, false
	}
}

func hostPresenceColor(status string) style.Color {
	col, _ := hostPresence(status)
	return col
}

func hostPresenceDot(status string) ui.Element {
	color, filled := hostPresence(status)
	dot := ui.Box().Style(style.Width(7), style.Height(7), style.Radius(3.5))
	if filled {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		dot.Style(s.Background(color))
	} else {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		dot.Border(1, color.Alpha(0.55))
	}
	return dot
}

// hostProtocolTile is the compact protocol identity used by host lists. A
// badge puts presence on the tile's bottom-right corner so the row keeps a
// single leading mark instead of a dot plus an icon. Table rows omit the
// badge because they already have a dedicated status column.
func hostProtocolTile(protocol, status string, withStatus bool) ui.Element {
	accent := hostProtocolAccent(protocol)
	// TODO(mygo 1.0): .Background(accent.Alpha(0.11)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(accent.Alpha(0.22)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	tile := ui.Box().Style(style.Width(22), style.Height(22), style.Radius(7), style.Background(accent.Alpha(0.11)), style.BorderWidth(1), style.BorderColor(accent.Alpha(0.22))).
		Label(hostproto.Label(protocol)).Tooltip(hostproto.Label(protocol))
	if withStatus {
		tile = tile.Label(hostproto.Label(protocol) + " · " + statusText(status)).
			Tooltip(hostproto.Label(protocol) + " · " + statusText(status))
		if status == "connected" || status == "online" {
			presence := hostPresenceColor(status)
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			tile.Border(1.35, presence.Alpha(0.62)).Shadow(0, 0, 7, 0, presence.Alpha(0.14))
		}
	}
	return tile.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(hostProtocolIcon(protocol)).Style(style.Width(12), style.Height(12), style.TextColor(accent))
		})
		if !withStatus {
			return
		}
		color, filled := hostPresence(status)
		badge := ui.Box().Style(style.Width(9), style.Height(9), style.Radius(4.5), style.Position(style.Absolute), style.Right(-2), style.Bottom(-2), style.BorderWidth(1.5), style.BorderColor(style.Palette.Surface))
		if filled {
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			badge.Style(s.Background(color).Shadow(0, 0, 6, 0, color.Alpha(0.42)))
		} else {
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			badge.Style(s.Background(style.Palette.Surface).Border(1.5, style.Palette.TextMuted.Alpha(0.50)))
		}
	})
}

func pill(text string, color style.Color) ui.Element {
	// TODO(mygo 1.0): .Background(color.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	el := ui.Row().Style(style.Gap(5), style.Align(style.Center), style.Padding(3, 8), style.Radius(999), style.Background(color.Alpha(0.12))).Children(func() {
		ui.Text(text).Style(style.FontSize(11), style.TextColor(color))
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
func iconButton(icon *ui.SVG, label string) ui.Element {
	return iconButtonSized(icon, label, iconButtonSize, iconButtonIcon)
}

// iconButtonSmall is the compact variant for dense rows such as removable
// attachment/path chips. It is square too and keeps the same optical center.
func iconButtonSmall(icon *ui.SVG, label string) ui.Element {
	return iconButtonSized(icon, label, 24, 12)
}

func iconButtonSized(icon *ui.SVG, label string, size, glyph float32) ui.Element {
	return ui.Button("").Label(label).Tooltip(label).
		Style(style.Width(size), style.Height(size), style.Padding(0), style.BorderWidth(0), style.BorderColor(style.Palette.Border), style.TextColor(style.Palette.TextMuted), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		ui.Icon(icon).Style(style.Width(glyph), style.Height(glyph))
	})
}

func labeledIconButton(icon *ui.SVG, label string) ui.Element {
	return ui.Button("").Label(label).Style(style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		ui.Row().Style(style.Gap(6), style.Grow(1), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(icon).Style(style.Width(15), style.Height(15))
			ui.Text(label).Style(style.FontSize(13))
		})
	})
}

func primaryIconButton(icon *ui.SVG, label string) ui.Element {
	return ui.PrimaryButton("").Style(style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		ui.Row().Style(style.Gap(6), style.Grow(1), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(icon).Style(style.Width(15), style.Height(15))
			ui.Text(label).Style(style.FontSize(13))
		})
	})
}

func divider() {
	ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(style.Palette.Border))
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
